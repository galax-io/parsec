# Glossary

How the reading of a run ends. Every read ends in exactly one of these.

| Term | Meaning | How to recognise it |
|---|---|---|
| **Clean end** | The log ended on a record boundary. What was delivered is the whole run. | `errors.Is(err, io.EOF)` |
| **Truncation** | The bytes ran out inside a record. What was delivered is a true beginning of the run; whether to use it is the consumer's decision. | `errors.Is(err, model.ErrTruncated)` |
| **Damage** | A record cannot be decoded. What was delivered is not a result. | `errors.Is(err, model.ErrDamaged)` |
| **Source failure** | The stream being read returned an error of its own. It says nothing about the log, and what was delivered is not a result. | None of the above |
