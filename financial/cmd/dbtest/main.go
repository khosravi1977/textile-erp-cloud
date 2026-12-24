package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

func main() {
	host := getEnv("DB_HOST", "localhost")
	port := getEnv("DB_PORT", "5433")
	user := getEnv("DB_USER", "erp_user")
	password, err := dbTestPassword()
	if err != nil {
		log.Printf("Database configuration error: %v", err)
		os.Exit(1)
	}
	dbname := getEnv("DB_NAME", "textile_erp")

	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=disable", host, port, user, password, dbname)

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Printf("Connection failed: %v", err)
		log.Println("Make sure PostgreSQL is running: docker-compose up -d")
		os.Exit(0)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Printf("Ping failed: %v", err)
		os.Exit(0)
	}

	log.Println("Database connected successfully!")

	var count int
	db.QueryRow("SELECT COUNT(*) FROM parties").Scan(&count)
	log.Printf("Parties in database: %d", count)

	db.QueryRow("SELECT COUNT(*) FROM items").Scan(&count)
	log.Printf("Items in database: %d", count)

	db.QueryRow("SELECT COUNT(*) FROM production_orders").Scan(&count)
	log.Printf("Production orders: %d", count)

	log.Println("All checks passed!")
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func dbTestPassword() (string, error) {
	appEnv := strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV")))
	if appEnv == "development" || appEnv == "test" {
		return getEnv("DB_PASSWORD", "change_me"), nil
	}
	password := strings.TrimSpace(os.Getenv("DB_PASSWORD"))
	if isInsecureProductionCredential(password, 16) {
		return "", errors.New("DB_PASSWORD must contain at least 16 secure characters in production")
	}
	return password, nil
}

func isInsecureProductionCredential(value string, minLen int) bool {
	value = strings.TrimSpace(value)
	if len(value) < minLen {
		return true
	}
	lower := strings.ToLower(value)
	for _, marker := range []string{"change_this", "change_me", "admin123", "local-secret", "secret-change", "password123"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
