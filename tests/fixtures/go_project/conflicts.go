package main

// Go fixture for conflict detection testing

func getUserId() string {
	return "user123"
}

// userId already exists — should generate a conflict warning
var userId = "existing_camelCase"

func processUserId(user_id string) string {
	return user_id + "-processed"
}
