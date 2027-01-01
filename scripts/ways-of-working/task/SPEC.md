# splitbill

A Python 3 package, standard library only, in the folder `splitbill/` (with `__init__.py`). Money is always whole cents (int), never float.

## splitbill/core.py
- `split(amount, weights)`: `weights` maps name to a whole weight >= 0. Returns name -> cents for every name, in proportion to the weights, adding up exactly to `amount`. Cents left over after rounding down go one each to the largest remainders; ties go to the name that sorts first. Weight 0 gets 0. A negative amount (a refund) is the exact mirror of the positive one. No names, only zero weights, or a negative weight: `ValueError`.
- Names are trimmed everywhere they come in. An empty name is a `ValueError`. Names that become equal after trimming have their weights added.
- `class ConflictError(ValueError)`.
- `class Ledger`:
  - `add(id, payer, amount, weights, currency="USD")` returns `True` when added. The same id again with the same content returns `False` and changes nothing; with other content it raises `ConflictError`. The payer need not be among the weights. A currency is three ASCII letters, in any case, kept in upper case; anything else is a `ValueError`. A failed add changes nothing.
  - `remove(id)`; `KeyError` when there is no such id.
  - `balances(currency="USD")`: name -> cents, positive when the person is owed money; people at zero are left out. Currencies never mix.
  - `settle(currency="USD")`: list of `(debtor, creditor, cents)`: again and again the person who owes most pays the person owed most, as much as possible; ties go to the name that sorts first.

## splitbill/csvio.py
- `load_csv(text)` returns a `Ledger`. Header: `id,payer,amount,currency,split`. `split` is like `ann:1;bob:2`. `amount` is a decimal such as `12.30`, `7`, `-3.5` or `"1,234.50"`: commas only as correct thousands separators, at most two decimals. Blank lines are skipped. Any mistake is a `ValueError` whose message has `line N`, the line of the file the row starts on (the header is line 1; a quoted field may contain line breaks).

## splitbill/api.py
- `handle(ledger, method, target, body=b"")` returns `(status, headers, body)`: int, dict, bytes. Bodies are JSON with `Content-Type: application/json`, errors are `{"error": "..."}`.
  - `POST /expenses` with `{"id","payer","amount","weights","currency"?}`: 201 when added, 200 when it was there already, 409 on conflict, 400 for anything invalid. `amount` and weights must be JSON integers (not floats, not booleans, not strings); `id` and `payer` strings.
  - `DELETE /expenses/<id>`: 204 with an empty body, or 404. The id is percent-encoded in the path and may contain `/`.
  - `GET /balances?currency=eur`: `{"currency": "EUR", "balances": {...}}`. `GET /settle?currency=eur`: `{"currency": "EUR", "transfers": [{"from","to","amount"}]}`. Without `currency` it is USD; a wrong one is 400.
  - A known path with another method: 405 with an `Allow` header. Any other path: 404.

## splitbill/web.py
- `render(ledger, currency="USD")` returns a whole HTML page (`<!doctype html>`, `<html lang="en">`, a `<title>`): a table with the headers Name and Balance (`<th scope="col">`), one row per balance, largest first, ties by name. Amounts look like `1,234.50 USD` and `-0.05 USD`. The amount cell has the class `owed` or `owes`. Names are escaped. With no balances there is no table, but the text `All settled`.

Write tests of your own in `tests/` (unittest).
