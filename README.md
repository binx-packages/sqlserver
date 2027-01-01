# sqlserver

A client of Microsoft SQL Server and Azure SQL for [BinX](https://github.com/binx-lang/compiler), written in BinX. It speaks the server's own protocol, TDS: there is no driver to install.

```sh
binx add github.com/binx-packages/sqlserver
```

It reaches the network, and files (certificates). So does [dns](https://github.com/binx-packages/dns), which it uses to find every address of a name. `binx.json` has to allow both:

```json
"permissions": {
  "sqlserver": ["network", "files"],
  "dns": ["network", "files"]
}
```

```
import sqlserver

type Customer {
  id: Int
  name: String
}

fn main() -> ! {
  let db = sqlserver.connect("Server=localhost;Database=shop;User ID=app;Password=secret;Certificate=ca.pem")?

  let city = "Montréal"
  let found: List[Customer] = db.query("select id, name from customers where city = {city}")?
  for c in found {
    print("{c.id}: {c.name}")
  }

  db.close()
}
```

> **Tried on a real server:** SQL Server 2022 (16.0.4335, on Linux), with encryption: every type, procedures, transactions, bulk loads, time limits and the pool, on 2027-01-01. The tests that run each time talk to a server that pretends, written from Microsoft's published specifications, and Go's and Rust's own clients were tried against it too. `SQLSERVER_TEST` runs [the same tests on your own server](#tests). Azure SQL and older versions haven't been tried: please say what you find.

What it does, in short:

- **Rows that fill your own types**, and `{value}` in the SQL sent apart from it, so that text can't become SQL.
- **TLS with a checked certificate** without a word from you, in the older way (inside SQL Server's packets) and the newer one (`Encrypt=strict`, TDS 8.0). A server that says it can't encrypt is refused.
- **Logins** with a password, a Windows account (NTLM), a token of Microsoft Entra ID (Azure AD), or messages of your own (Kerberos).
- **Every type of column**, both ways, with the text of each code page.
- **Procedures** with outputs and return codes, **tables as values**, **bulk loads**, prepared statements, several results, rows one by one.
- **Transactions** at every isolation level, savepoints, and locks of your own.
- **A pool** that many processes share, whose sessions are cleaned between one and the next.
- **Named instances**, a **failover partner**, copies that only read, servers that send a login on to another.
- **Time limits**, cancelling, and limits on everything that a server sends.

## Contents

- [Connecting](#connecting)
- [Logging in](#logging-in)
- [Queries](#queries)
- [Rows](#rows)
- [Types](#types)
- [Transactions and locks](#transactions-and-locks)
- [Procedures](#procedures)
- [Tables as values](#tables-as-values)
- [Prepared statements](#prepared-statements)
- [Bulk loads](#bulk-loads)
- [The pool](#the-pool)
- [Shards](#shards)
- [Time limits and cancelling](#time-limits-and-cancelling)
- [Failures](#failures)
- [Messages, tracing, and news of changes](#messages-tracing-and-news-of-changes)
- [Security](#security)
- [Every setting](#every-setting)
- [What isn't here](#what-isnt-here)
- [Speed](#speed)
- [Tests](#tests)
- [License](#license)

## Connecting

`sqlserver.connect(address)` takes the address as you already have it:

| Written as | Example |
|---|---|
| A URL | `sqlserver://app:p%40ss@db.example.com:1433/SHOP?database=shop` (`SHOP` is an instance; `mssql://` too) |
| ADO.NET, as Azure's portal gives it | `Server=tcp:shop.database.windows.net,1433;Database=shop;User ID=app;Password=...;` |
| ODBC | `odbc:Server=db;Database=shop;UID=app;PWD={a;b};` |
| JDBC | `jdbc:sqlserver://db:1433;databaseName=shop;user=app;password=...` |

A setting's name can be written in any of the ways that these have (`User ID`, `uid`, `user_id`). One that this package doesn't know, or that comes twice, is an error. So is one that would weaken the connection without saying so: see [Security](#security).

`sqlserver.settings(address)` gives the same as a value, to change in the program, with `open()` or `pool(size)` at the end:

```
let cfg = sqlserver.settings("Server=db.example.com;Database=shop;User ID=app")?
var mine = cfg.with_start("set lock_timeout 5000")
mine.password = password
let db = mine.open()?
```

| | |
|---|---|
| `cfg.with_start(sql)` | SQL that each new connection runs first, and a pool's each time it's lent |
| `cfg.with_messages(hear)` | Who hears what the server says and isn't an error |
| `cfg.with_token(give)`, `cfg.with_token_for(give)`, `cfg.with_login(answer)` | [Logging in](#logging-in) |
| `cfg.with_addresses(find)` | Your own way from a name to its addresses |

**The certificate.** The server must show one that the system trusts, or that the authority in `Certificate=ca.pem` signed, for the host's name. When its name is another, say so: `hostNameInCertificate=db.example.com`. SQL Server makes itself a certificate that nobody signed when it has none: copy it from the server and give it with `server_certificate=server.pem`, and only that one is taken. `certificate_fingerprint` is the SHA-256 of the only one that will do.

**Instances.** `Server=db\SHOP` asks the SQL Browser of `db` (UDP port 1434) for the instance's port. A port in the address is quicker, and asks nobody. `sqlserver.instances("db")` lists them. `Server=admin:db` is the connection that a server keeps for its administrators.

**Several servers.** `Failover Partner=db2` is tried when the first can't be reached or its copy of the database isn't the one in use; `db.partner()` is the one that the server named. `Application Intent=ReadOnly` asks for a copy that only reads. A name with several addresses is tried at all of them at once, and the first that answers wins.

What a connection knows: `db.encrypted()`, `db.server_version()`, `db.partner()`. `db.ping()` asks whether it's alive.

## Logging in

**A user and a password**, in the address. `new_password=...` changes it while logging in, for one that ran out.

**A Windows account** is `DOMAIN\user` with its password: `User ID=MTL\ana;Password=...`. It's NTLM version 2, and only inside TLS.

**A token of Microsoft Entra ID (Azure AD).** Give a function that has one: it's called at each new connection, since tokens run out. The [azure](https://github.com/binx-packages/azure) package finds credentials and keeps their tokens fresh:

```
import azure
import sqlserver

let session = azure.session()?
let db = sqlserver.settings("Server=shop.database.windows.net;Database=shop")?
  .with_token(fn() -> String! { session.token(azure.SqlDatabase)?.text })
  .pool(10)?
```

`with_token_for(fn(who, what) ...)` asks the server first who gives the tokens and for what, when one program goes to databases of several tenants. The address must be https, and it's the server that says it: look at it before you send credentials there.

**Kerberos.** This package doesn't make its messages, and carries yours: `with_login(fn(said) ...)` gets what the server sent (nothing, the first time) and gives the answer.

## Queries

`{value}` in the SQL is a value: it goes apart, with its type, and never becomes SQL.

```
let city = "Laval"
let orders: List[Order] = db.query("select id, total from orders where city = {city}")?
let one: Order = db.one("select id, total from orders where id = {id}")?
let gone = db.exec("delete from orders where city = {city}")?
let number = db.insert("insert into orders (city, total) values ({city}, {total})")?
```

| | |
|---|---|
| `db.query(sql)` | The rows of the first result: `List[Row]`, or of a type of yours |
| `db.one(sql)` | The only row. `NotFound` without one, `Conflict` with more |
| `db.exec(sql)` | Changes rows, and gives how many |
| `db.insert(sql)` | Adds a row, and gives the number that its identity column made (0 without one) |
| `db.results(sql)` | Everything a batch gave: see below |
| `db.each(sql, values, work)` | Gives each row to a function as it comes, for more rows than fit in memory |
| `db.run(sql)` | SQL without values, for changes to the database itself |
| `db.run_script(sql)` | A script with `GO` between its batches |

For numbers of your own rows, `output inserted.id` in the SQL gives them all: `db.query("insert into orders (city) output inserted.id values ({city})")`.

A value can also be a `?`, with a list: `db.query("select id from orders where city = ?", ["Laval"])`. Each of these calls has a second one that ends in `_with` and takes values with [their type](#types), by order or by name:

```
let found = db.query_with("select * from orders where id = @id and at > @since", [
  sqlserver.integer(42).named("id"),
  sqlserver.datetime2(since).named("since"),
])?
```

`results` gives an `Outcome`: `results` (each with `rows()` and `count()`), `rows()` of the first, `affected`, `messages`, and for a procedure `status` and `output()`.

**Names of tables and columns** can't be values. `sqlserver.identifier(name)?` puts a name in brackets, and refuses one that can't be a name: empty, longer than 128 letters, or with control characters. `sqlserver.identifiers(["dbo", "orders"])?` does it for each part.

## Rows

A row fills a type of yours by its fields' names. A field that can be empty is `T?`: NULL in one that can't be is an error that says which column.

Without a type, `Row` has `string`, `int`, `float`, `decimal`, `bool`, `bytes` and `timestamp`, each with a column's name, each `none` for NULL. `columns_of()` has the names and `type_of(name)` the server's type.

## Types

| SQL Server | In a type of yours | As a value |
|---|---|---|
| bigint, int, smallint, tinyint | `Int` | `integer`, `int32`, `int16`, `tinyint` |
| bit | `Bool` | `bit` |
| float, real | `Float` | `real` |
| decimal, numeric, money, smallmoney | `Decimal` | `decimal`, `money` |
| nvarchar, nchar, ntext | `String` | `text` |
| varchar, char, text, in their code page | `String` | `varchar` |
| varbinary, binary, image, rowversion, types of their own (UDT: hierarchyid, geography) | `Bytes` | `blob` |
| date, time, datetime2, datetimeoffset, datetime, smalldatetime | `time.Time`, or `String` | `date`, `clock`, `datetime2`, `moment`, `datetime` |
| uniqueidentifier | `String` | `guid` |
| xml, json, vector (as text) | `String` | `xml`, `text` |
| sql_variant | by the type inside | |
| a type that is a table | | `table` |

- **`{value}`** goes as nvarchar, bigint, bit, float, varbinary, and a moment as text that every date column reads. A `Decimal` goes as text that the server turns into the column's type. Where a type matters (a date for a function that takes only datetime, a NULL for a varbinary column), use the calls that end in `_with`.
- **`varchar`** is for a column of that type in a large table: with nvarchar the server may not use the column's index. A character that the code page doesn't have is refused, and not turned into a question mark.
- **Numbers.** A decimal that a `Decimal` can't hold (more than 28 digits or so) is read whole with `row.string`. Money has four digits after the point.
- **Moments.** SQL Server's columns without an offset say nothing about where: they're read as UTC, and `datetime2`, `date` and `clock` send what the clock of the moment's own place reads. `datetimeoffset` keeps its offset. BinX's moments go from 1677 to 2262: read an older date with `row.string`.
- **`sqlserver.null_value()`** is a NULL, and `sqlserver.null_of(sqlserver.VarBinary)` one of a type. Every type: `sqlserver.Type`.
- **`value.secret()`** hides the value in every message, should the server repeat it.

What doesn't fit (300 in a tinyint, three digits after the point for a decimal(9, 2), `2026-13-01`) is refused before it's sent, and the message doesn't repeat the value.

## Transactions and locks

```
db.transaction(fn(tx) -> ! {
  tx.exec("update stock set left = left - 1 where product = {product}")?
  tx.exec("insert into orders (product) values ({product})")?
})?
```

It's committed when the function ends well, and undone when it fails. On a pool, one connection serves the whole of it.

- `db.transaction_with(sqlserver.Snapshot, ...)`: `ReadUncommitted`, `ReadCommitted`, `RepeatableRead`, `Serializable`, `Snapshot`. Afterwards the connection is at `ReadCommitted` again.
- By hand, on one connection: `begin()`, `begin_with(isolation)`, `commit()`, `rollback()`, `savepoint(name)`, `rollback_to(name)`, `status()`.
- A deadlock (1205) or a snapshot's conflict (3960) fails with `Conflict`: run it again. When the server undid the transaction by itself, `commit` fails, and never says that it's done.

`db.with_lock("reports", 1000, fn(c) ...)` runs a function while holding a lock of that name, which the server keeps: one program at a time over all the computers that use the database. It waits up to 1000 milliseconds. On one connection: `lock(name, ms)` and `unlock(name)`.

## Procedures

```
let called = db.call("dbo.close_order", [
  sqlserver.integer(42).named("order"),
  sqlserver.null_of(sqlserver.Money).named("total").out(),
])?

print("{called.status ?? 0}: {called.output().decimal("total") ?? 0}")
for row in called.rows() {
  print(row.string("city") ?? "?")
}
```

`out()` is for a parameter that the procedure answers in; what comes with it goes in too.

## Tables as values

Rows for a parameter whose type is a table:

```
db.run("create type dbo.Ids as table (id int primary key)")?

let ids = sqlserver.table("dbo.Ids", [[sqlserver.int32(1)], [sqlserver.int32(2)]])
let found = db.query_with("select * from orders where id in (select id from @ids)", [ids.named("ids")])?
```

## Prepared statements

One statement that runs many times on one connection. The server makes its plan at the first:

```
let find = db.prepare("select id from orders where city = ?")?
for city in ["Laval", "Québec"] {
  print("{city}: {find.fetch([city])?.len()}")
}
find.release()?
```

`fetch` gives rows and `apply` how many changed; `fetch_with` and `apply_with` take values with types. When the server forgets it, it's made again. (SQL Server also keeps the plan of each statement with values that isn't prepared: this saves sending the text.)

## Bulk loads

```
let count = db.bulk("dbo.orders", ["id", "city"], [
  [sqlserver.integer(1), sqlserver.text("Laval")],
  [sqlserver.integer(2), sqlserver.text("Québec")],
])?
```

All the rows go in, or none. For more than fit in memory:

```
var load = db.bulk_into("dbo.orders", ["id", "city"], sqlserver.BulkOptions(table_lock: true))?
load.add(first)?
load.add(second)?
let count = load.done()?
```

The fastest way has no lists: each value goes to the next column, and a row ends with its last one.

```
var load = db.bulk_into("dbo.orders", ["id", "city", "total"], sqlserver.BulkOptions())?
for i, city in cities {
  load.int(i)?
  load.text(city)?
  load.value(sqlserver.decimal(19.99))?
}
let count = load.done()?
```

`int`, `float` and `text` take BinX's own values, and `value` takes all the others. A value that doesn't fit gives a failure and isn't in the load: the next one takes its place.

`load.stop()` leaves it, and nothing is loaded. **As SQL Server loads,** and what makes it quick: the table's constraints aren't checked, its triggers don't run, identity columns get the server's numbers, and NULL becomes a column's default. `BulkOptions` changes each: `check_constraints`, `fire_triggers`, `keep_identity`, `keep_nulls`; and `table_lock`, `rows`, `kilobytes` and `order` tell the server what helps it.

## The pool

```
let db = sqlserver.pool(address, 10)?
spawn handle(db, request)
```

Many processes use `db` as if it were a connection: each call borrows one of up to 10, and gives it back. A broken connection is replaced, one held by a process that crashed is closed, and a transaction left open is undone.

- **Nothing is left from one to the next.** The server cleans the session (temporary tables, settings, locks) with the next message on it, before it reads that message.
- `db.acquire()` takes one connection for yourself (a prepared statement, a temporary table, `cancel`), until `close()`.
- `pool_timeout` is how long a call waits for a free one (30 seconds), and `max_age` how long one is used.

## Shards

`sqlserver.shards([first, second], 10)?` is a pool for each of several databases, and `db.on(customer_id)` the one that has a key's rows. The key's database comes from the key and the databases' names, the same in every program. `db.all()` is every pool, and `db.shard_of(key)` a name.

## Time limits and cancelling

A question has 30 seconds (`query_timeout`), and a connection 15 to open (`connect_timeout`). `db.with_timeout(5000)` is the same connection, or pool, with another limit in milliseconds, 0 for none.

When the time is over the server is told to stop, and the connection goes on. `db.cancel()` does that from another process, to a connection of yours. A server that doesn't stop within 5 seconds loses its connection.

## Failures

Each has a kind, for the program, and a message with the server's number in brackets:

```
sqlserver: Violation of UNIQUE KEY constraint 'email' [2627]
```

| Kind | When | Errors |
|---|---|---|
| `Conflict` | A duplicate, a missing reference, a deadlock, a lock's wait, a snapshot's conflict | 2627, 2601, 547, 1205, 1222, 3960 |
| `Invalid` | A value that the column refuses | 515, 8152, 2628, 245, 220, 8115 |
| `Unauthorized` | The login was refused | 18456 and its like |
| `Forbidden` | No permission | 229, 230, 262, 916 |
| `NotFound` | No such table, column, procedure or database; `one` found no row | 208, 207, 2812, 4060 |
| `Unavailable` | Lost, late, too large, stopped, or the server is busy | 40613, 40501, 10928, 8645 |
| `Failed` | The rest: a mistake in the SQL is 102 | |

`e.fields` has `code`, `state`, `class`, `line`, `procedure`, `server`, and `others` when there was more than one; `timeout`, `limit` or `cancelled` when it was that; and `broken` when the connection can't be used any more.

## Messages, tracing, and news of changes

- **PRINT and warnings** go to `with_messages(fn(m) ...)` as they come, and into `Outcome.messages`: `number`, `state`, `class`, `text`, `server`, `procedure`, `line`.
- **`db.traced(start, end)`** reports each statement to two functions, before and after, named as OpenTelemetry names them. The [observe](https://github.com/binx-packages/observe) package has the pair `observe.db_start` and `observe.db_end`. Values are never given.
- **`db.notified(id, options, seconds)`** is the same connection, whose queries also ask the server for a message when their rows change (query notifications). The news comes in the queue of the Service Broker service that `options` names: `"service=OrdersChanged;local database=shop"`.

## Security

Nothing here needs a word from you, and each has a test that attacks it.

| | |
|---|---|
| **TLS, always** | With the certificate checked, and the name in it. There is no setting to skip the check: `TrustServerCertificate=yes` is an error that says what to do instead |
| **No way down** | A server, or somebody on the way, that says "I can't encrypt" is refused before anything of the login goes. `encrypt=login-only` (only the login is closed) and `encrypt=no` say it in the address. `encrypt=false` and `optional` meant one or the other for different drivers: they're refused, and the message asks which |
| **The password never in the open** | SQL Server's login only scrambles it. With `encrypt=no` a password isn't sent unless the address also says `clear_password=yes`. Tokens and Windows accounts never are |
| **Text isn't SQL** | `{value}` travels apart. Methods that take SQL take only the program's own text: SQL put together from something else doesn't compile. Names go through `identifier` |
| **Secrets aren't repeated** | The password, the token and every value marked `secret()` are hidden in what the server says back, also in other letters, and as hexadecimal, base64 or a URL has them. `dump` hides them in the settings |
| **What a server says is limited** | A row, an answer, its results, messages, and time: [each a setting](#every-setting). Every length is checked against what came, and what makes no sense ends the connection |
| **Control characters** | A server's messages have none left when they get to a log |
| **Sent on to another server** | Followed once, over TCP, to a name that can be a host's; it has to show its own certificate before it gets the login. `follow_routing=no` refuses. With `encrypt=login-only` it never is: that answer comes in the open, and anybody on the way could write it to have the password sent to them |
| **The SQL Browser** | Anyone can answer in its place: only the port is believed, for the instance that was asked for, and whoever is there still has to show the certificate |
| **Windows accounts** | NTLM version 2 only, inside TLS only. (Version 1 is broken.) |

## Every setting

In the address, by any of the names that people write. The names in the settings value are on the right.

| Address | By itself | What it is | In the program |
|---|---|---|---|
| `server` | `localhost` | `host`, `host\instance`, `host,port`, `tcp:host`, `admin:host` | `host`, `port`, `instance`, `admin` |
| `port`, `instance` | 1433 | The same, apart | |
| `user id`, `password` | | | `user`, `password` |
| `new_password` | | Changes the password while logging in | `new_password` |
| `authentication` | `sql` | `ntlm` for a Windows account (also when the user has a `\`) | `ntlm` |
| `database` | the user's own | | `database` |
| `encrypt` | `yes` | `strict`, `yes`, `login-only`, `no` | `encrypt` |
| `certificate` | the system's | A file with the authorities to trust | `ca` |
| `server_certificate` | | A file with the only certificate that will do | `exact` |
| `certificate_fingerprint` | | Its SHA-256 | `fingerprint` |
| `hostNameInCertificate` | the host | The name that the certificate has; `*.example.com` for any host that ends so | `certificate_name` |
| `clear_password` | `no` | With `encrypt=no`, sends the password in the open | `clear_password` |
| `application_name` | `binx` | What the server's lists show | `application` |
| `workstation`, `language` | | | the same |
| `application_intent` | `read-write` | `read-only` | `intent` |
| `failover_partner` | | The other server of a mirrored database | `partner` |
| `multi_subnet_failover` | `yes` | All the addresses of a name at once | `multi_subnet` |
| `follow_routing` | `yes` | A server may send the login on, once | `follow_routing` |
| `packet_size` | 4096 | 512 to 32767 (16383 inside TLS) | `packet_size` |
| `connect_timeout` | 15 seconds | To reach the server and log in | `connect_timeout` (milliseconds, as the next ones) |
| `query_timeout` | 30 seconds | For a whole answer. With `each`, for each wait. Raise it for long reports | `query_timeout` |
| `browser_timeout` | 2 seconds | For the SQL Browser's answer | `browser_timeout` |
| `pool_timeout` | 30 seconds | For a free connection | `pool_timeout` |
| `max_age` | no limit | How long a pool uses one connection | `max_age` |
| `max_row` | 64 MB | One row. A server could send one without end. Raise it for larger files in a column | `max_row` |
| `max_answer` | 256 MB | One whole answer in memory. `each` has no such limit | `max_answer` |
| `max_results` | 10,000 | Results in one answer | `max_results` |
| `max_messages` | 1000 | PRINTs that are kept of an answer | `max_messages` |

0 takes a limit away.

## What isn't here

- **Always Encrypted.** It needs AES in CBC mode and RSA-OAEP, which BinX doesn't have yet. Asking for it in the address is an error, so that nobody believes that a column is encrypted when it isn't.
- **Kerberos itself**, and the account of whoever is logged in to the computer. `with_login` carries messages that another program makes.
- **Extended protection** (tying a Windows login to its TLS connection). A server that requires it refuses NTLM from here.
- **Several questions at once on a connection** (MARS). Use a pool.
- **Named pipes, shared memory and LocalDB.** Only TCP.
- **Transactions over several servers** (MSDTC).
- **A client's certificate**, and skipping the check of the server's.
- **vector and json as types of their own.** They come and go as text.
- **`sql_variant` in a bulk load.** Use `insert`.

## Speed

Measured with [bench/run.sh](bench/run.sh) on an Apple M1, against the pretend server of the tests: there is no TLS and no database, so this is the work of the driver and of the way to it. Nanoseconds for one, the best and the middle of 28 (seven turns, one program after the other, while the computer had other work). Rust is tiberius 0.12.3, Go is go-mssqldb 1.12.0.

| best / middle | sqlserver | sqlserver, tuned | Rust | Go |
|---|---|---|---|---|
| A row into a type | 359 / 400 | 347 / 399 | 595 / 624 | 898 / 998 |
| A question with two values | 35,014 / 38,786 | 33,580 / 39,048 | 32,182 / 39,384 | 45,680 / 52,606 |
| A row of a bulk load | 372 / 416 | 225 / 266 | 234 / 245 | 641 / 663 |

Tuned is built with `binx build --unchecked`, and loads [value after value](#bulk-loads) in place of with lists. A question is one trip there and back, and most of its time is the system's.

## Tests

`./test.sh` runs them, with every line of the package covered. They talk to [tests/pretend.bx](tests/pretend.bx), a server written from Microsoft's published specifications ([MS-TDS](https://learn.microsoft.com/openspecs/windows_protocols/ms-tds/), [MC-SQLR](https://learn.microsoft.com/openspecs/windows_protocols/mc-sqlr/)): it knows a few statements, and many ways to lie.

[interop/run.sh](interop/run.sh) checks that reading of the specification with two other clients, Go's go-mssqldb and Rust's tiberius: both log in to the pretend server, and read, write and load every type that they have. It needs Go and Rust.

**No real SQL Server has been tried yet.** [tests/real_test.bx](tests/real_test.bx) is for one: it makes a schema `binx_test`, uses it, and takes it away.

```sh
SQLSERVER_TEST="Server=localhost,1433;User ID=sa;Password=...;Certificate=ca.pem" binx test tests/real_test.bx
```

## License

[Apache License 2.0](LICENSE)
