// The same work with Go's driver for SQL Server.
package main

import (
	"database/sql"
	"fmt"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
	"github.com/shopspring/decimal"
)

const rows = 100_000
const asks = 2_000

type order struct {
	id    int64
	city  string
	price decimal.Decimal
	at    time.Time
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func show(name string, since time.Time, n int, answer int) {
	fmt.Printf("%s|Go|%d|%d\n", name, time.Since(since).Nanoseconds()/int64(n), answer)
}

func read(db *sql.DB) []order {
	all, err := db.Query("numbers 100000")
	must(err)
	var out []order
	for all.Next() {
		var o order
		must(all.Scan(&o.id, &o.city, &o.price, &o.at))
		out = append(out, o)
	}
	must(all.Err())
	return out
}

func main() {
	db, err := sql.Open("sqlserver", "odbc:server=127.0.0.1;port=27055;user id=app;password={p@ss;w0rd é};database=shop;encrypt=disable")
	must(err)
	db.SetMaxOpenConns(1)
	read(db)

	for i := 0; i < 4; i++ {
		t := time.Now()
		sum := 0
		for _, o := range read(db) {
			sum += int(o.id) + len(o.city)
		}
		show("a row into a type", t, rows, sum)
	}

	for i := 0; i < 4; i++ {
		t := time.Now()
		sum := 0
		for i := 0; i < asks; i++ {
			var id int64
			var city string
			must(db.QueryRow("select @p1 as id, @p2 as city", i, "Montréal").Scan(&id, &city))
			sum += int(id) + len(city)
		}
		show("a question with two values", t, asks, sum)
	}

	for i := 0; i < 4; i++ {
		t := time.Now()
		tx, err := db.Begin()
		must(err)
		load, err := tx.Prepare(mssql.CopyIn("orders", mssql.BulkOptions{}, "id", "big", "float", "city"))
		must(err)
		for i := 0; i < rows; i++ {
			_, err = load.Exec(i, int64(i)*1000, 1.5, "Québec")
			must(err)
		}
		r, err := load.Exec()
		must(err)
		n, err := r.RowsAffected()
		must(err)
		must(load.Close())
		must(tx.Commit())
		show("a row of a bulk load", t, rows, int(n))
	}
}
