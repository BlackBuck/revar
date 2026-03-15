package main

import "fmt"

func main() {
	user_id := fetchUser(42)
	fmt.Println(user_id)
}

func fetchUser(user_id int) string {
	return fmt.Sprintf("user_%d", user_id)
}

func validateUserId(user_id string) bool {
	return len(user_id) > 0
}
