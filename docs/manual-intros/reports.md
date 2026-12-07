A report is a table with a short summary of its rows. The summary is made from the rows of the table, so a number and the rows behind it cannot disagree. Each report has a page here, and its table has a page in the [table reference](reference-tables.md).

A report page lists the thresholds the report draws, then every card and every list it can show. For each card it says what it counts and when it is not known. A number that rests on things VirtLens could not check never stands alone as a count. When none of the things could be checked, the card is not known and gives the reason. When some could not, the card keeps its count and says how many are left out. [What a dash means](not-known.md) explains the rule.

A threshold has a default. It is set by a flag of `virtlens serve`, or, where the page says so, by a setting of the cluster. The [command line reference](command-serve.md) lists the flags.
