package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	authorizationv1 "k8s.io/api/authorization/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
)

func main() {
	var (
		user       = flag.String("user", "", "ServiceAccount для проверки (format: system:serviceaccount:namespace:name)")
		sa         = flag.String("sa", "", "ServiceAccount name (использует namespace из флага)")
		namespace  = flag.String("namespace", "default", "Namespace для проверки")
		operation  = flag.String("op", "", "Операция для тестирования (format: verb/resource или create/pods)")
		kubeconfig = flag.String("kubeconfig", "", "Путь к kubeconfig")
	)

	flag.Parse()

	config, err := clientcmd.BuildConfigFromFlags("", getKubeconfigPath(*kubeconfig))
	if err != nil {
		fmt.Printf("❌ Ошибка загрузки kubeconfig: %v\n", err)
		os.Exit(1)
	}

	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		fmt.Printf("❌ Ошибка создания клиента: %v\n", err)
		os.Exit(1)
	}

	// Определяем пользователя для проверки
	targetUser := *user
	if *sa != "" {
		targetUser = fmt.Sprintf("system:serviceaccount:%s:%s", *namespace, *sa)
	}

	if targetUser == "" {
		fmt.Println("❌ Укажите пользователя через -user или -sa")
		os.Exit(1)
	}

	if *operation != "" {
		// Тестируем конкретную операцию
		testSpecificOperation(clientset, *namespace, targetUser, *operation)
	} else {
		// Показываем все доступные операции для этой роли
		testRoleOperations(clientset, *namespace, targetUser)
	}
}

func testSpecificOperation(clientset *kubernetes.Clientset, namespace, user, operation string) {
	// Разбиваем операцию на verb и resource
	parts := strings.Split(operation, "/")
	if len(parts) != 2 {
		fmt.Printf("❌ Неверный формат операции: %s\n", operation)
		fmt.Printf("   Используйте: verb/resource (например: create/pods или get/pods)\n")
		return
	}

	verb := strings.TrimSpace(parts[0])
	resource := strings.TrimSpace(parts[1])

	if verb == "" || resource == "" {
		fmt.Printf("❌ Неверный формат операции: %s\n", operation)
		fmt.Printf("   Используйте: verb/resource (например: create/pods или get/pods)\n")
		return
	}

	allowed, reason := checkUserPermission(clientset, namespace, user, resource, verb)

	fmt.Printf("🔍 Тестирование операции для: %s\n", user)
	fmt.Printf("   Namespace: %s\n", namespace)
	fmt.Printf("   Операция:  %s %s\n", verb, resource)
	fmt.Printf("   Результат: ")

	if allowed {
		fmt.Printf("✅ РАЗРЕШЕНО\n")
	} else {
		fmt.Printf("❌ ЗАПРЕЩЕНО\n")
		if reason != "" {
			fmt.Printf("   Причина:   %s\n", reason)
		}
	}
}

func testRoleOperations(clientset *kubernetes.Clientset, namespace, user string) {
	fmt.Printf("🔍 Тестирование прав для: %s\n", user)
	fmt.Printf("   Namespace: %s\n\n", namespace)

	// Тестовые операции для разных ролей
	testOperations := []struct {
		verb     string
		resource string
		desc     string
	}{
		// Pod operations
		{"get", "pods", "Просмотр pod"},
		{"list", "pods", "Список pods"},
		{"watch", "pods", "Мониторинг pods"},
		{"create", "pods", "Создание pod"},
		{"update", "pods", "Обновление pod"},
		{"delete", "pods", "Удаление pod"},
		{"patch", "pods", "Частичное обновление pod"},

		// Deployment operations
		{"get", "deployments", "Просмотр deployment"},
		{"list", "deployments", "Список deployments"},
		{"create", "deployments", "Создание deployment"},
		{"update", "deployments", "Обновление deployment"},
		{"delete", "deployments", "Удаление deployment"},
		{"patch", "deployments", "Частичное обновление deployment"},

		// ConfigMap operations
		{"get", "configmaps", "Просмотр configmap"},
		{"list", "configmaps", "Список configmaps"},
		{"create", "configmaps", "Создание configmap"},
		{"update", "configmaps", "Обновление configmap"},
		{"delete", "configmaps", "Удаление configmap"},
		{"patch", "configmaps", "Частичное обновление configmap"},

		// Secret operations
		{"get", "secrets", "Просмотр secret"},
		{"list", "secrets", "Список secrets"},
		{"create", "secrets", "Создание secret"},
		{"update", "secrets", "Обновление secret"},
		{"delete", "secrets", "Удаление secret"},

		// Service operations
		{"get", "services", "Просмотр service"},
		{"list", "services", "Список services"},
		{"create", "services", "Создание service"},
		{"update", "services", "Обновление service"},
		{"delete", "services", "Удаление service"},
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ОПЕРАЦИЯ\tОПИСАНИЕ\tРЕЗУЛЬТАТ\t")

	for _, op := range testOperations {
		allowed, _ := checkUserPermission(clientset, namespace, user, op.resource, op.verb)
		result := "❌"
		if allowed {
			result = "✅"
		}
		fmt.Fprintf(w, "%s/%s\t%s\t%s\t\n", op.verb, op.resource, op.desc, result)
	}

	w.Flush()
}

func checkUserPermission(clientset *kubernetes.Clientset, namespace, user, resource, verb string) (bool, string) {
	authClient := clientset.AuthorizationV1()

	sar := &authorizationv1.SubjectAccessReview{
		Spec: authorizationv1.SubjectAccessReviewSpec{
			User: user,
			ResourceAttributes: &authorizationv1.ResourceAttributes{
				Namespace: namespace,
				Verb:      verb,
				Resource:  resource,
			},
		},
	}

	result, err := authClient.SubjectAccessReviews().Create(context.TODO(), sar, metav1.CreateOptions{})
	if err != nil {
		return false, fmt.Sprintf("Ошибка: %v", err)
	}

	return result.Status.Allowed, result.Status.Reason
}

func getKubeconfigPath(userPath string) string {
	if userPath != "" {
		return userPath
	}
	if envPath := os.Getenv("KUBECONFIG"); envPath != "" {
		return envPath
	}
	return clientcmd.RecommendedHomeFile
}
