# CMP-08 Composition Filer

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)** — free, open-source tools for micro and small businesses in India and the Philippines.

Explainer: https://sreenivas-sadhu-prabhakara.github.io/cmp-08-composition-filer/

## What it does

GST composition dealers pay a CA every quarter for a return that needs little more than one number. This tool takes each quarter's turnover and:

- **works out the composition tax** — the base × the rate, split equally into CGST and SGST/UTGST, each rounded to the rupee;
- **lays out the CMP-08** — outward supplies, inward supplies under reverse charge, tax payable, interest — across IGST, CGST, SGST/UTGST and cess, with its due date and status. A statement filed from 1 November 2026 gets the new lines (goods, other services, services on which an app pays the tax); one filed before keeps the single outward line;
- **keeps app sales apart** — orders through a food app or other operator that pays the GST itself carry no composition tax, but count towards the turnover cap;
- **adds interest** on tax paid late (or still unpaid, to today);
- **prepares the annual GSTR-4** — the quarter-by-quarter liability from your CMP-08s, rate-wise outward supplies, tax paid and still owed, and the late fee if it goes in late;
- **warns as turnover nears the cap** — running aggregate turnover against the cap, warnings at 80% and 90%, a projection of the year at the current pace, an eligibility check on last year's turnover, and what to do if the cap is crossed.

Each CMP-08 and the GSTR-4 download as a JSON worksheet; the whole year prints as one sheet.

### Worked example

A trader, April–June 2025: taxable sales ₹12,34,567.89, exempt sales ₹3,00,000, paid 28 July (due 18 July).

| | |
|---|---|
| Tax base (taxable only, for a trader) | ₹12,34,567.89 |
| CGST 0.5% = ₹6,172.84 → | ₹6,173 |
| SGST 0.5% = ₹6,172.84 → | ₹6,173 |
| Interest, 10 days at 18% a year, per head | ₹30 |
| **Total to pay** | **₹12,406** |

This example is a test (`TestCMP08WorkedExampleTraderPaidLate`).

## Who it's for

Composition-scheme kirana stores and small retailers under the ₹1.5 crore turnover cap — and manufacturers, restaurants and section 10(2A) service providers on the scheme, whose rates and bases the tool also carries.

## The named rules it implements

| Rule | Instrument | In the tool |
|---|---|---|
| Composition rate for a trader: 1% (0.5% CGST + 0.5% SGST) of the turnover of **taxable** supplies in the State | CGST Act 2017 s. 10(1); CGST Rules 2017 r. 7 | Default, **editable** |
| Manufacturer: 1% of turnover in the State (exempt included) | Same | Default, **editable** |
| Restaurant service: 5% of turnover in the State | CGST Act s. 10(1)(b); r. 7 | Default, **editable** |
| Service provider option: 6%, ₹50 lakh limit | CGST Act s. 10(2A); Notification 2/2019-Central Tax (Rate) | Default, **editable** |
| Eligibility cap: preceding-year aggregate turnover up to ₹1.5 crore; lower (₹75 lakh) in certain special category States | CGST Act s. 10(1); Notification 14/2019-Central Tax | Default, **editable — check current rules** |
| The option lapses from the day the year's aggregate turnover exceeds the limit | CGST Act s. 10(3) | Cap warning names the quarter |
| Intimation of the lapse on GST CMP-04 within 7 days | CGST Rules r. 6(2) | Stated in the warning — check current rules |
| Aggregate turnover: taxable + exempt supplies across all registrations on the PAN, excluding inward reverse-charge supplies | CGST Act s. 2(6) | Cap total |
| Outward supplies on three lines: 1 goods, 1(a) services, 1(b) services through an operator liable under s. 9(5); tax payable is 1 + 1(a) + 2. In force from 1 November 2026; one outward line before | CMP-08 Table 3 and GSTR-4 Table 5, as replaced by [Notification 05/2026-Central Tax](https://taxguru.in/wp-content/uploads/2026/10/central-tax-notification-no-05-2026-gst-rules-amended-for-2026-27.pdf), 26 October 2026, paras 27 and 50 | Picked by the filing date. The notification does not name the first period: check the lines on the portal |
| No composition tax on services for which the e-commerce operator pays under s. 9(5), but they count in aggregate turnover | Same notification, CMP-08 instruction 3C; restaurant service since 1 January 2022: [Circular 167/23/2021-GST](https://www.gstcouncil.gov.in/sites/default/files/2024-06/circular-167-2021-gst.pdf) | A field of its own in each quarter |
| Goods may be sold through an e-commerce operator that collects tax at source, within the State only, since 1 October 2023; services through one may not | CGST Act s. 10(2)(d) and 10(2A)(c), in force by [Notification 28/2023-Central Tax](https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-28-2023.pdf); operator's duties in [Notification 36/2023-Central Tax](https://gstcouncil.gov.in/sites/default/files/2024-05/gst-ct-36-2023.pdf) | Stated under Scope, **not checked** |
| CMP-08 by the 18th of the month after the quarter | CGST Rules r. 62 | Default day, **editable** |
| GSTR-4 by 30 June after the year from FY 2024-25; by 30 April up to FY 2023-24 | CGST Rules [r. 62(1)](https://taxinformation.cbic.gov.in/content/html/tax_repository/gst/rules/cgst_rules/active/chapter8/rule62_v1.00.html), proviso added by [Notification 12/2024-Central Tax](https://www.gstcouncil.gov.in/sites/default/files/2024-09/central-tax-12-2024-11072024.pdf), 10 July 2024 | Picked by financial year; both dates **editable**. Extensions for single years are not built in |
| A GSTR-4 can no longer be filed three years after its due date | Finance Act 2023, in force from 1 October 2023; [GSTN advisory of 29 October 2025](https://services.gst.gov.in/services/advisoryandreleases/read/540), applied on the portal from December 2025 | Said beside an unfiled GSTR-4 that old |
| Interest on tax paid late, 18% a year | CGST Act s. 50(1) | Default, **editable** |
| Tax and interest rounded to the nearest rupee (50 paise and up rounds up) | CGST Act s. 170 | Every amount payable |
| GSTR-4 late fee: ₹50/day (₹20 nil), capped at ₹2,000 (₹500 nil), CGST + SGST together | CGST Act s. 47, as reduced by notification | Default, **editable — check current rules** |
| GSTIN check character (base-36, weights 1 and 2) | GSTIN format | Validated on save |

## Install and run

Go 1.25 or later, standard library only:

```sh
go build -o cmp-08-composition-filer .
./cmp-08-composition-filer                 # http://127.0.0.1:8080/
./cmp-08-composition-filer -addr 127.0.0.1:8137 -data ~/gst/composition.json

gofmt -l . && go vet ./... && go test ./...
```

Layout: `internal/composition/` holds the rules (pure functions, tested). `server.go` and `store.go` are the local JSON API and the data file. `web/` is the embedded interface. `docs/` is the GitHub Pages explainer.

Data stays on your machine: one JSON file (owner-only permissions, written atomically), loopback-only server, no outbound network call of any kind. Amounts are held in integer paise and travel as decimal-rupee text; no binary float is used for money.

## Scope and accuracy

- **A preparation aid, not a filing service and not tax advice.** It files nothing and talks to no government system; you enter the figures on the GST portal yourself. Every rate, cap, warning level, due date, interest rate and late fee is a parameter you can edit, because they change by notification — check current rules before you pay.
- **The JSON downloads are worksheets** laid out like the forms. They are not the GSTN offline-tool upload schema, which we have not reproduced.
- **Not covered:** normal-scheme tax for the part of a year after the cap is crossed (the tool flags the quarter and says the figures need re-working); the GSTR-4 inward-supplies tables (from your purchase register), TDS/TCS credit and refund sections; the scheme's other conditions (no inter-State outward supplies of goods, no supplies of services through an e-commerce operator that must collect tax at source — goods through one are allowed within your State, notified goods a manufacturer may not make, the limit on other services); CMP-02 / CMP-04 forms themselves; tax-rate-wise detail of reverse-charge purchases (entered as totals).
- **Judgement calls made in this build:** where you do not say how much of the sales was services, a trader's or manufacturer's sales are shown as goods and a restaurant's or service provider's as services, and the statement says so; before 1 November 2026 the form had no line for sales on which an operator pays the tax, so the tool leaves them out of line 1 and says so beside the statement; turnover on other GSTINs under the same PAN is counted from the first quarter, so the cap warning comes early rather than late; the year-end projection assumes the remaining quarters run at the average of those entered; the 80% and 90% warning levels are this tool's convention; exempt supplies are excluded from the base for the services option (editable — check current rules).
- The GSTIN check verifies the check character only, not that the registration is active.

## Changes on 22 December 2026

- CMP-08 and GSTR-4 have the lines in force from 1 November 2026. Statements filed earlier keep the old layout and the same figures.
- Sales on which an app pays the GST have their own field. If you run a restaurant and had put them under taxable sales, the tax for those quarters was too high: open the quarter and move them. The tool then shows what was due, not what you paid. If you filed with app sales on line 1, you paid more than "Paid through CMP-08" says: ask a tax adviser about the difference.
- GSTR-4 for FY 2023-24 and earlier is counted late from 30 April. The tool used 30 June for every year, so its late fee for those years was too low. If you had typed another due date yourself, that date stays in force for every year, and the GSTR-4 says so beside the date. Check it under Rates and dates.

## Licence

MIT — see [LICENSE](LICENSE).
