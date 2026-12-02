package dbtest

import "testing"

func TestCheckRefusesALiveDatabase(t *testing.T) {
	if Check("postgres://u:p@localhost:5432/app?sslmode=disable") == nil {
		t.Fatal("a database without test in its name must be refused")
	}
	if err := Check("postgres://u:p@localhost:55432/app_test?sslmode=disable"); err != nil {
		t.Fatal(err)
	}
}
