// Command provision-admin creates one administrator using operator database access.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	authdatabase "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/database"
	authpassword "github.com/CSCE-3701-Amara/amara/internal/auth/adapters/password"
	authapplication "github.com/CSCE-3701-Amara/amara/internal/auth/application"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	email := flag.String("email", "", "administrator email address")
	flag.Parse()
	if *email == "" || flag.NArg() != 0 {
		return fmt.Errorf("usage: provision-admin -email ADDRESS (read password from stdin)")
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	password, err := io.ReadAll(io.LimitReader(os.Stdin, 1025))
	if err != nil || len(password) > 1024 {
		return fmt.Errorf("could not read the administrator password from stdin")
	}
	defer clear(password)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("invalid database configuration")
	}
	defer pool.Close()

	repo, err := authdatabase.NewRegistrationRepository(pool)
	if err != nil {
		return err
	}
	checker, err := authpassword.NewHIBPChecker(&http.Client{Timeout: 10 * time.Second})
	if err != nil {
		return err
	}
	id, err := authapplication.ProvisionSystemAdmin(ctx, repo, checker, *email, strings.TrimSuffix(strings.TrimSuffix(string(password), "\n"), "\r"))
	if err != nil {
		return err
	}
	fmt.Printf("Provisioned system administrator %s\n", id)
	return nil
}
