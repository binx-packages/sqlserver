// Rust's client for SQL Server (tiberius) against the pretend server of the tests: what it
// sends must come back as it was, and what BinX's server says must read the same here.
use std::fmt::Debug;

use chrono::{DateTime, FixedOffset, NaiveDate, NaiveDateTime, NaiveTime, TimeZone};
use tiberius::numeric::Numeric;
use tiberius::{AuthMethod, Client, Config, EncryptionLevel, IntoRow, Row, Uuid};
use tokio::net::TcpStream;
use tokio_util::compat::{Compat, TokioAsyncWriteCompatExt};

type Any = Box<dyn std::error::Error>;

fn check<T: PartialEq + Debug>(failed: &mut u32, what: &str, got: T, want: T) {
    if got != want {
        *failed += 1;
        println!("  {what}: got {got:?}, expected {want:?}");
    }
}

async fn open(port: u16, auth: AuthMethod) -> Result<Client<Compat<TcpStream>>, Any> {
    let mut c = Config::new();
    c.host("localhost");
    c.port(port);
    c.database("shop");
    c.encryption(EncryptionLevel::Required);
    c.trust_cert_ca("../../tests/data/ca.pem");
    c.authentication(auth);
    let tcp = TcpStream::connect(("127.0.0.1", port)).await?;
    tcp.set_nodelay(true)?;
    Ok(Client::connect(c, tcp.compat_write()).await?)
}

fn types(failed: &mut u32, r: &Row) {
    let day = NaiveDate::from_ymd_opt(2026, 12, 31).unwrap();
    let f = failed;
    check(f, "tiny", r.get::<u8, _>("tiny"), Some(255));
    check(f, "small", r.get::<i16, _>("small"), Some(-2));
    check(f, "number", r.get::<i32, _>("number"), Some(-5));
    check(f, "big", r.get::<i64, _>("big"), Some(i64::MAX));
    check(f, "fixed", r.get::<i32, _>("fixed"), Some(42));
    check(f, "yes", r.get::<bool, _>("yes"), Some(true));
    check(f, "real", r.get::<f32, _>("real"), Some(1.5));
    check(f, "float", r.get::<f64, _>("float"), Some(-2.25));
    check(f, "decimal", r.get::<Numeric, _>("decimal").map(|n| (n.value(), n.scale())), Some((-12345678901234567890123456789, 10)));
    check(f, "price", r.get::<f64, _>("price"), Some(1234.5678));
    check(f, "small_money", r.get::<f64, _>("small_money"), Some(-1.5));
    check(f, "date", r.get::<NaiveDate, _>("date"), Some(day));
    check(f, "time", r.get::<NaiveTime, _>("time"), NaiveTime::from_hms_nano_opt(23, 59, 58, 123456700));
    check(f, "datetime2", r.get::<NaiveDateTime, _>("datetime2"), day.and_hms_milli_opt(23, 59, 58, 123));
    let at = FixedOffset::west_opt(5 * 3600).unwrap().from_local_datetime(&day.and_hms_milli_opt(20, 0, 0, 500).unwrap()).unwrap();
    check(f, "offset", r.get::<DateTime<FixedOffset>, _>("offset"), Some(at));
    check(f, "small_datetime", r.get::<NaiveDateTime, _>("small_datetime"), day.and_hms_opt(13, 45, 0));
    check(f, "guid", r.get::<Uuid, _>("guid").map(|u| u.to_string()), Some("6f9619ff-8b86-d011-b42d-00c04fc964ff".into()));
    for (n, want) in [("varchar", "café"), ("japanese", "日本"), ("char", "ab  "), ("nchar", "aé"), ("long", "abé"), ("text", "café"), ("ntext", "aé")] {
        check(f, n, r.get::<&str, _>(n), Some(want));
    }
    check(f, "nothing", r.get::<&str, _>("nothing"), None);
    for (n, want) in [("binary", &[0u8, 1, 255][..]), ("blob", &[0, 255, 16]), ("image", &[0, 1, 255])] {
        check(f, n, r.get::<&[u8], _>(n), Some(want));
    }
    check(f, "xml", r.get::<&tiberius::xml::XmlData, _>("xml").map(|x| x.to_string()), Some("<a/>".into()));
}

async fn all(failed: &mut u32, port: u16) -> Result<(), Any> {
    let mut c = open(port, AuthMethod::sql_server("app", "p@ss;w0rd é")).await?;

    // (It doesn't read sql_variant or types of their own: the row without them.)
    let r = c.simple_query("types_plain").await?.into_row().await?.unwrap();
    types(failed, &r);

    let at = FixedOffset::west_opt(5 * 3600).unwrap().with_ymd_and_hms(2026, 12, 31, 20, 0, 0).unwrap();
    let long = "é".repeat(20000);
    let id = Uuid::parse_str("6f9619ff-8b86-d011-b42d-00c04fc964ff")?;
    let r = c
        .query(
            "select @P1 as a, @P2 as b, @P3 as c, @P4 as d, @P5 as e, @P6 as f, @P7 as g, @P8 as h, @P9 as i, @P10 as j",
            &[&"Québec 雪 🍁", &42i64, &2.5f64, &true, &&[0u8, 255][..], &at, &Option::<&str>::None, &long, &id, &Numeric::new_with_scale(1999, 2)],
        )
        .await?
        .into_row()
        .await?
        .unwrap();
    check(failed, "city", r.get::<&str, _>("a"), Some("Québec 雪 🍁"));
    check(failed, "n", r.get::<i64, _>("b"), Some(42));
    check(failed, "f", r.get::<f64, _>("c"), Some(2.5));
    check(failed, "yes", r.get::<bool, _>("d"), Some(true));
    check(failed, "photo", r.get::<&[u8], _>("e"), Some(&[0u8, 255][..]));
    check(failed, "at", r.get::<DateTime<FixedOffset>, _>("f"), Some(at));
    // (It sends its NULLs without a type, and reads those as a bit.)
    check(failed, "none", r.get::<bool, _>("g"), None);
    check(failed, "long", r.get::<&str, _>("h"), Some(long.as_str()));
    check(failed, "id", r.get::<Uuid, _>("i"), Some(id));
    check(failed, "price", r.get::<Numeric, _>("j"), Some(Numeric::new_with_scale(1999, 2)));

    let two = c.simple_query("two").await?.into_results().await?;
    check(failed, "two", two.iter().map(|r| r.len()).collect::<Vec<_>>(), vec![1, 2]);

    let many = c.simple_query("numbers 5000").await?.into_first_result().await?;
    check(failed, "numbers", many.iter().map(|r| r.get::<i32, _>("id").unwrap()).sum::<i32>(), 12497500);
    check(failed, "row", many[1].get::<&str, _>("city"), Some("Québec"));

    check(failed, "affected", c.execute("update orders", &[]).await?.total(), 2);

    let refused = async { c.simple_query("fail 547 16 The INSERT conflicted").await?.into_results().await }.await;
    match refused {
        Err(tiberius::error::Error::Server(e)) => {
            check(failed, "error", (e.code(), e.state(), e.class(), e.message(), e.server(), e.procedure(), e.line()), (547, 1, 16, "The INSERT conflicted", "PRETEND", "close_order", 3));
        }
        other => {
            *failed += 1;
            println!("  error: {other:?}");
        }
    }

    let mut c = open(port, AuthMethod::sql_server("app", "p@ss;w0rd é")).await?;
    let mut load = c.bulk_insert("orders").await?;
    for i in 0..3000i32 {
        load.send((i, i as i64 * 10_000_000_000, i as f64 / 2.0, "Québec").into_row()).await?;
    }
    check(failed, "loaded", load.finalize().await?.total(), 3000);
    let back = c.simple_query("loaded").await?.into_first_result().await?;
    check(failed, "read back", back.len(), 3000);
    check(failed, "read back", back[2999].get::<i64, _>("big"), Some(29_990_000_000_000));
    c.close().await?;
    Ok(())
}

#[tokio::main(flavor = "current_thread")]
async fn main() -> Result<(), Any> {
    let mut failed = 0;
    all(&mut failed, 27050).await?;
    open(27054, AuthMethod::aad_token("tok.en")).await?.close().await?;
    if failed > 0 {
        println!("Rust: {failed} failed");
        std::process::exit(1);
    }
    println!("Rust: everything right");
    Ok(())
}
