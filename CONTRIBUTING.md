# Contributing to sqlserver

Thanks for helping! sqlserver is BinX's client of Microsoft SQL Server and Azure SQL.

## Reporting a problem or an idea

Questions and open-ended ideas go to the [discussions board](https://github.com/orgs/binx-lang/discussions), shared by every BinX repository. For a bug or a concrete change, use the issue forms: they ask for what's needed to act on it (the smallest example, `binx --version`, your system). Search the issues first; it may already be there. A security problem goes to GitHub's private [Report a vulnerability](https://github.com/binx-packages/sqlserver/security/advisories/new) form, never a public issue.

What helps most now: running the tests (`SQLSERVER_TEST`, in the README) on Azure SQL, or on a SQL Server other than 2022, and saying what happened, with the server's version.

## Where things are

`sqlserver.bx` is only the door: the `export` lines of what people use, and what each folder holds. The code is in the folders, named by topic, and [postgres](https://github.com/binx-packages/postgres) has the same ones. A new thing a connection does goes in the file of its topic (`queries/transactions.bx`, `queries/cancelling.bx`...), inside `extend Conn { ... }`: it's then a function of every connection.

Two things stay in `connection/connections.bx`, beside `Conn` itself, because the compiler looks for them there: `query` and `one` with the `blocks` and `one_block` that fill a type, and the function that writes a moment for the SQL (`time_text`).

`tests/pretend.bx` is a server that pretends, for the tests. `rows/codepages/` is written by `tools/codepages.py`: change that, and not the files.

## Pull requests

Every change comes with a test, and `./test.sh` passes, with every line run. What a hostile server could send comes with the attack. `interop/run.sh` tries Go's and Rust's clients against the pretend server: run it when you change that one. Write from Microsoft's specifications ([MS-TDS](https://learn.microsoft.com/openspecs/windows_protocols/ms-tds/), [MC-SQLR](https://learn.microsoft.com/openspecs/windows_protocols/mc-sqlr/)), and say which part. Format with `binx fmt`, and say what changed in the README.

For anything bigger than a fix, open an issue first. One pull request per change.

Everything else (how to behave, what makes a good change) is in the [BinX contributing guide](https://github.com/binx-lang/compiler/blob/main/CONTRIBUTING.md).

## License of contributions

This repository is licensed under the [Apache License, Version 2.0](LICENSE). By sending a pull request, you agree that your contribution is licensed the same way (section 5 of the license), including its patent grant. Only send code you wrote yourself, or code whose license allows it.
