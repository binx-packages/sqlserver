// Go's driver for SQL Server against the pretend server of the tests: what it sends must
// come back as it was, and what BinX's server says must read the same here.
package main

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	mssql "github.com/microsoft/go-mssqldb"
)

const account = "user id=app;password={p@ss;w0rd é};database=shop;certificate=../../tests/data/ca.pem;"

var failed = 0

func check(what string, got, want any) {
	g, w := fmt.Sprint(got), fmt.Sprint(want)
	if g != w {
		failed++
		fmt.Printf("  %s: got %s, expected %s\n", what, g, w)
	}
}

func must(what string, err error) {
	if err != nil {
		failed++
		fmt.Printf("  %s: %v\n", what, err)
	}
}

func open(address string) *sql.DB {
	db, err := sql.Open("sqlserver", address)
	must("open", err)
	return db
}

func text(v any) string {
	switch x := v.(type) {
	case nil:
		return "NULL"
	case []byte:
		return hex.EncodeToString(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05.9999999 -07:00")
	default:
		return fmt.Sprint(x)
	}
}

// Every type that the server sends, by the name of its column.
var types = map[string]string{
	"tiny": "255", "small": "-2", "number": "-5", "big": "9223372036854775807", "fixed": "42", "yes": "true",
	"real": "1.5", "float": "-2.25", "decimal": hex.EncodeToString([]byte("-1234567890123456789.0123456789")),
	"money": hex.EncodeToString([]byte("-922337203685477.5808")), "price": hex.EncodeToString([]byte("1234.5678")),
	"small_money": hex.EncodeToString([]byte("-1.5000")), "date": "2026-12-31 00:00:00 +00:00",
	"time": "0001-01-01 23:59:58.1234567 +00:00", "datetime2": "2026-12-31 23:59:58.123 +00:00",
	"offset": "2026-12-31 20:00:00.5 -05:00", "datetime": "2026-12-31 23:59:59.997 +00:00",
	"small_datetime": "2026-12-31 13:45:00 +00:00", "varchar": "café", "japanese": "日本", "char": "ab  ", "nchar": "aé",
	"binary": "0001ff", "long": "abé", "blob": "00ff10", "xml": "<a/>", "variant": "7", "nothing": "NULL",
	"untyped": "NULL", "no_xml": "NULL", "no_text": "NULL", "place": "0102", "text": "café", "ntext": "aé", "image": "0001ff",
	"guid": "ff19966f868b11d0b42d00c04fc964ff",
}

// `strict`: this driver compares the versions of the protocol as numbers, and 8.0 is a
// smaller one than 7.3. So there it sends moments without their offset, and ends a load
// with four bytes less: those two aren't compared.
func all(db *sql.DB, strict bool) {
	ctx := context.Background()

	rows, err := db.Query("types please")
	must("types", err)
	names, _ := rows.Columns()
	seen := 0
	for rows.Next() {
		seen++
		values := make([]any, len(names))
		into := make([]any, len(names))
		for i := range values {
			into[i] = &values[i]
		}
		must("types", rows.Scan(into...))
		for i, n := range names {
			check(n, text(values[i]), types[n])
		}
		check("columns", len(names), len(types))
	}
	must("types", rows.Err())
	check("rows", seen, 1)

	// What Go sends comes back.
	when := time.Date(2026, 12, 31, 20, 0, 0, 500_000_000, time.FixedZone("", -5*3600))
	var city, plain string
	var n int64
	var f float64
	var yes bool
	var photo []byte
	var at time.Time
	var none sql.NullString
	var long string
	big := string(make([]rune, 0))
	for i := 0; i < 20000; i++ {
		big += "é"
	}
	must("values", db.QueryRow("select @p1 as a, @p2 as b, @p3 as c, @p4 as d, @p5 as e, @p6 as f, @p7 as g, @p8 as h, @p9 as i",
		"Québec 雪 🍁", 42, 2.5, true, []byte{0, 255}, when, nil, mssql.VarChar("Laval"), big).
		Scan(&city, &n, &f, &yes, &photo, &at, &none, &plain, &long))
	check("city", city, "Québec 雪 🍁")
	check("n", n, 42)
	check("f", f, 2.5)
	check("yes", yes, true)
	check("photo", hex.EncodeToString(photo), "00ff")
	if !strict {
		check("at", at.UTC(), when.UTC())
	}
	check("none", none.Valid, false)
	check("plain", plain, "Laval")
	check("long", long == big, true)

	// By name, prepared, and several results.
	must("named", db.QueryRow("select @city as city", sql.Named("city", "Laval")).Scan(&city))
	check("named", city, "Laval")
	st, err := db.Prepare("select @p1 as city")
	must("prepare", err)
	for _, c := range []string{"Lévis", "Gatineau"} {
		must("prepared", st.QueryRow(c).Scan(&city))
		check("prepared", city, c)
	}
	must("unprepare", st.Close())

	two, err := db.Query("two please")
	must("two", err)
	count := 0
	for {
		for two.Next() {
			count++
		}
		if !two.NextResultSet() {
			break
		}
	}
	must("two", two.Err())
	check("two", count, 3)

	// Many rows.
	many, err := db.Query("numbers 5000")
	must("numbers", err)
	sum := 0
	for many.Next() {
		var id int
		var c string
		var price []byte
		var t time.Time
		must("numbers", many.Scan(&id, &c, &price, &t))
		sum += id
		if id == 1 {
			check("row", c+" "+string(price), "Québec 20.00")
		}
	}
	check("numbers", sum, 12497500)

	// A procedure's outputs and its code.
	out := "Laval"
	var status mssql.ReturnStatus
	_, err = db.Exec("dbo.close_order", sql.Named("order", 42), sql.Named("city", sql.Out{Dest: &out, In: true}), &status)
	must("procedure", err)
	check("output", out, "Laval")
	check("status", status, 5)

	// An error has all its fields.
	_, err = db.Exec("fail 547 16 The INSERT conflicted")
	if e, ok := err.(mssql.Error); ok {
		check("error", fmt.Sprintf("%d %d %d %s %s %d", e.Number, e.State, e.Class, e.Message, e.ProcName, e.LineNo), "3621 1 16 The statement has been terminated.  3")
		check("first error", e.All[0].Message, "The INSERT conflicted")
	} else {
		check("error", err, "an mssql.Error")
	}

	// Transactions and savepoints.
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSnapshot})
	must("begin", err)
	r, err := tx.Exec("update orders")
	must("update", err)
	affected, _ := r.RowsAffected()
	check("affected", affected, 2)
	must("commit", tx.Commit())
	tx, err = db.Begin()
	must("begin", err)
	must("rollback", tx.Rollback())

	// A bulk load, read back.
	tx, err = db.Begin()
	must("begin", err)
	load, err := tx.Prepare(mssql.CopyIn("orders", mssql.BulkOptions{Tablock: true}, "id", "big", "float", "cents", "city", "old_time", "flag"))
	must("load", err)
	for i := 0; i < 3000; i++ {
		_, err = load.Exec(i, int64(i)*1e10, float64(i)/2, "19.99", "Québec", time.Date(2026, 12, 31, 13, 45, 0, 0, time.UTC), true)
		if err != nil {
			must("load", err)
			break
		}
	}
	r, err = load.Exec()
	must("load", err)
	if err == nil && !strict {
		affected, _ = r.RowsAffected()
		check("loaded", affected, 3000)
	}
	must("load", load.Close())
	must("commit", tx.Commit())

	// Stopped in the middle, and the connection goes on.
	soon, end := context.WithTimeout(ctx, 200*time.Millisecond)
	_, err = db.ExecContext(soon, "wait please")
	end()
	check("stopped", err != nil, true)
	must("after", db.QueryRow("select @p1 as a", 7).Scan(&n))
	check("after", n, 7)
}

func main() {
	for i, a := range []string{
		"odbc:server=localhost;port=27050;encrypt=true;" + account,
		"odbc:server=localhost;port=27051;encrypt=strict;" + account,
		"odbc:server=localhost;port=27052;encrypt=true;" + account,
	} {
		db := open(a)
		db.SetMaxOpenConns(1)
		all(db, i == 1)
		db.Close()
	}

	db := open("odbc:server=localhost;port=27053;encrypt=true;authenticator=ntlm;user id=MTL\\ana;password={p@ss;w0rd é};certificate=../../tests/data/ca.pem")
	must("windows", db.Ping())
	db.Close()

	c, err := mssql.NewAccessTokenConnector("server=localhost;port=27054;encrypt=true;certificate=../../tests/data/ca.pem", func() (string, error) { return "tok.en", nil })
	must("token", err)
	db = sql.OpenDB(c)
	must("token", db.Ping())
	db.Close()

	if failed > 0 {
		fmt.Println("Go:", failed, "failed")
		os.Exit(1)
	}
	fmt.Println("Go: everything right")
}
