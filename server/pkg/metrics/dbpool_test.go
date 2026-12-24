package metrics

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

func TestRegisterDBPoolEmitsPoolStats(t *testing.T) {
	Init()
	db, err := sql.Open("mysql", "u:p@tcp(127.0.0.1:3306)/db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	RegisterDBPool("test-role", db)
	fams, err := Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, f := range fams {
		if strings.HasPrefix(f.GetName(), "im_db_pool_") {
			found[f.GetName()] = true
		}
	}
	for _, name := range []string{"im_db_pool_open", "im_db_pool_in_use", "im_db_pool_wait_count_total"} {
		if !found[name] {
			t.Fatalf("未采集到指标 %s", name)
		}
	}
}
