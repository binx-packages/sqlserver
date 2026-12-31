// The same work with tiberius, Rust's client for SQL Server.
use std::time::Instant;

use chrono::NaiveDateTime;
use futures_util::TryStreamExt;
use rust_decimal::Decimal;
use tiberius::{AuthMethod, Client, Config, EncryptionLevel, IntoRow, QueryItem};
use tokio::net::TcpStream;
use tokio_util::compat::{Compat, TokioAsyncWriteCompatExt};

const ROWS: usize = 100_000;
const ASKS: usize = 2_000;

type Any = Box<dyn std::error::Error>;

#[allow(dead_code)]
struct Order {
    id: i64,
    city: String,
    price: Decimal,
    at: NaiveDateTime,
}

fn show(name: &str, since: Instant, n: usize, answer: usize) {
    println!("{name}|Rust|{}|{answer}", since.elapsed().as_nanos() as usize / n);
}

async fn read(c: &mut Client<Compat<TcpStream>>) -> Result<Vec<Order>, Any> {
    let mut out = Vec::new();
    let mut all = c.simple_query("numbers 100000").await?;
    while let Some(item) = all.try_next().await? {
        if let QueryItem::Row(r) = item {
            out.push(Order {
                id: r.get::<i32, _>(0).unwrap() as i64,
                city: r.get::<&str, _>(1).unwrap().to_string(),
                price: r.get(2).unwrap(),
                at: r.get(3).unwrap(),
            });
        }
    }
    Ok(out)
}

#[tokio::main(flavor = "current_thread")]
async fn main() -> Result<(), Any> {
    let mut config = Config::new();
    config.host("127.0.0.1");
    config.port(27055);
    config.database("shop");
    config.encryption(EncryptionLevel::NotSupported);
    config.authentication(AuthMethod::sql_server("app", "p@ss;w0rd é"));
    let tcp = TcpStream::connect("127.0.0.1:27055").await?;
    tcp.set_nodelay(true)?;
    let mut c = Client::connect(config, tcp.compat_write()).await?;
    read(&mut c).await?;

    for _ in 0..4 {
        let t = Instant::now();
        let sum = read(&mut c).await?.iter().map(|o| o.id as usize + o.city.len()).sum();
        show("a row into a type", t, ROWS, sum);
    }

    for _ in 0..4 {
        let t = Instant::now();
        let mut sum = 0;
        for i in 0..ASKS {
            let r = c.query("select @P1 as id, @P2 as city", &[&(i as i64), &"Montréal"]).await?.into_row().await?.unwrap();
            sum += r.get::<i64, _>(0).unwrap() as usize + r.get::<&str, _>(1).unwrap().len();
        }
        show("a question with two values", t, ASKS, sum);
    }

    for _ in 0..4 {
        let t = Instant::now();
        let mut load = c.bulk_insert("orders").await?;
        for i in 0..ROWS {
            load.send((i as i32, i as i64 * 1000, 1.5f64, "Québec").into_row()).await?;
        }
        let n = load.finalize().await?.total() as usize;
        show("a row of a bulk load", t, ROWS, n);
    }
    Ok(())
}
