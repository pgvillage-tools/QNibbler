# QNReporter

QNReporter writes a QNibbler health report from the command line: for weekly reports
run by cron or a systemd timer on a server without a desktop. It is one program with
no dependencies; copy it to the server and run it.

It runs either

- a **report file** (`.qnr`) exported from QNibbler (*Report builder › Export…*): the
  report with a copy of every query it uses, so the server needs nothing else; or
- a **built-in report**: `"Health report"` or `"Quick check"`.

against **one database**, always **read-only**, and writes the same self-contained HTML
report as QNibbler (no internet needed to open it).

A `.qnr` file is a snapshot of the report and its queries: after changing a query in
QNibbler, export the report again and copy the new file to the server. The built-in
reports come with QNReporter and change only with a new version of it.

## Examples

```sh
QNReporter --file /opt/qnreporter/weekly.qnr --host db1 --db sales --user monitor \
           --out /var/reports/{host}-{db}-{date}.html

QNReporter --report "Health report" --out /tmp/health.html     # PG* variables, local socket

QNReporter --list /opt/qnreporter/weekly.qnr                   # what is in the file
```

## Options

| Option | |
|---|---|
| `--file FILE` | a report file (`.qnr`) exported from QNibbler |
| `--report NAME` | a built-in report: `"Health report"`, `"Quick check"` |
| `--host`, `--port`, `--db`, `--user`, `--sslmode` | the connection, as with psql |
| `--out FILE` | the HTML report; `{host}`, `{db}`, `{date}` (2026-12-15), `{time}` (0605) and `{report}` are filled in. Default `{report}-{host}-{db}-{date}.html` |
| `--timeout SEC` | statement timeout per query, default 120 (0 = none) |
| `--summary FILE` | also the result as JSON, for a monitoring system (see below); `-` is the standard output. Placeholders as `--out` |
| `--list` | show the chapters and queries, run nothing |
| `--version`, `--help` | |

## Connection and password

As psql: an option that is not given comes from `PGHOST`, `PGPORT`, `PGDATABASE`,
`PGUSER`, `PGSSLMODE`, or a service in `pg_service.conf` (`PGSERVICE`); without a host
it uses the local socket, without a user the operating system user.

The password is **never** an option (it would show in `ps` and the shell history): it
comes from `~/.pgpass` of the user running QNReporter, or from `PGPASSWORD`.

```
# ~/.pgpass (chmod 600)
db1:5432:sales:monitor:secret
```

The user needs read access to the statistics and settings views; a member of
`pg_monitor` sees nearly everything the reports use. `pg_hba.conf rules` reads
`pg_hba_file_rules`, which by default only a superuser may read; without it that check
shows as *skipped* and the rest of the report is made as usual.

## Exit code

| Code | |
|---|---|
| 0 | all is well, or only information |
| 1 | warnings, or checks that failed (the report is not complete) |
| 2 | critical findings |
| 3 | no report: wrong options, no connection, the file could not be written |

On the screen one line, e.g.

```
Health report – db1/sales: 0 critical, 4 warnings, 0 failed, 11 passed → /var/reports/db1-sales-2026-12-15.html
```

## Summary for a monitoring system

`--summary FILE` writes the result as JSON too, so Nagios, Zabbix or a script can read
it without opening the HTML. It is written for every run, also when there is no report
(exit code 3): then with `error` and without `counts`. With `--summary -` the JSON goes
to the standard output and the line above to the standard error.

```json
{
  "report": "Health report", "host": "db1", "db": "sales",
  "generated": "2026-12-15T06:00:04+01:00",
  "overall": "warning", "exit_code": 1,
  "counts": { "critical": 0, "warning": 4, "failed": 0, "ok": 11, "info": 15, "skipped": 1 },
  "findings": [
    { "chapter": "Vacuum", "check": "Tables with dead rows", "status": "warning",
      "reason": "orders: dead_pct = 23.1 (above 20)" }
  ],
  "html": "/var/reports/db1-sales-2026-12-15.html"
}
```

`overall` and `status` are `ok`, `info`, `warning`, `failed` or `critical`; the
findings are the warnings, failed and critical checks, worst first.

## Weekly with cron

One line per database (the DBA keeps control; a script can call QNReporter for several):

```cron
# every Monday at 06:00
0 6 * * 1  /usr/local/bin/QNReporter --file /opt/qnreporter/weekly.qnr --host db1 --db sales --user monitor --out /var/reports/{host}-{db}-{date}.html
5 6 * * 1  /usr/local/bin/QNReporter --file /opt/qnreporter/weekly.qnr --host db2 --db crm   --user monitor --out /var/reports/{host}-{db}-{date}.html
```

## Weekly with a systemd timer

`/etc/systemd/system/qnreporter-sales.service`

```ini
[Unit]
Description=QNReporter weekly report for db1/sales

[Service]
Type=oneshot
User=monitor
ExecStart=/usr/local/bin/QNReporter --file /opt/qnreporter/weekly.qnr --host db1 --db sales --out /var/reports/{host}-{db}-{date}.html
# exit code 1 and 2 are findings, not a failed run
SuccessExitStatus=1 2
```

`/etc/systemd/system/qnreporter-sales.timer`

```ini
[Unit]
Description=QNReporter weekly report for db1/sales

[Timer]
OnCalendar=Mon *-*-* 06:00
Persistent=true

[Install]
WantedBy=timers.target
```

```sh
sudo systemctl daemon-reload && sudo systemctl enable --now qnreporter-sales.timer
```

## Installing

- **Linux**: `sudo install -m 755 QNReporter /usr/local/bin/` (amd64 or arm64 package).
- **macOS**: the program is not signed with an Apple Developer ID; once:
  `xattr -d com.apple.quarantine QNReporter`.
- **Windows**: `QNReporter.exe`; the password file is `%APPDATA%\postgresql\pgpass.conf`.
  Windows may warn the first time (the program is not signed).

A newer QNibbler may write report files in a newer format; QNReporter then says so and
asks to be updated. Use the same version of QNibbler and QNReporter.
