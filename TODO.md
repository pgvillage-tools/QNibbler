# QNibbler – to do

Ideas agreed for later. Done items move to CHANGELOG.md. The numbers are for talking
about the items; a new item gets the next free number, a done item keeps its number free.

## To do

Items 1–4 are done in 2.15.0 (see CHANGELOG.md).

5. **Optional parts in a query** *(agreed 2026-12-21, for the next release; the idea of
   2026-12-15)*. A part of the SQL in **double brackets** is only used when its
   parameter is given:

   ```sql
   select usename, datname, state, query
   from pg_stat_activity
   [[where usename = {username}]]
   ```

   At run time a small box asks for the values. A value fills `{username}` safely (as
   with detail queries) and the brackets go; an empty value removes the whole part, so
   the query shows everything.
   - several optional parts: `where true [[and usename = {username}]] [[and datname = {database}]]`;
   - a `{name}` outside double brackets is required; the box does not run without it;
   - `[[ … ]]` only counts when it holds a `{name}` and is not inside quotes or
     comments, so PostgreSQL's own brackets (`tags[1]`, `ARRAY[[1,2],[3,4]]`) never
     clash (the notation of Metabase);
   - the box remembers the last values per query; Enter runs, Esc cancels; Run on click
     shows the box; automatic Refresh reuses the last values;
   - History keeps the SQL as it ran; reports, the Advisor and QNReporter keep skipping
     such queries; Format leaves `[[` and `]]` alone.
   - **Built to be removed without a trace** if it does not work out: all logic in one
     package of its own (`internal/optsql`, standard library only, its own specs), the
     box in one file of its own, one connection point just before a query runs, **no
     new field in the query file** (the notation lives only in the SQL text), no other
     changes in reports, the Advisor or QNReporter. Removing it is: delete the package
     and the file, and the one line at the connection point; no switch in Settings.
   *(medium)*

## Long term

6. **Master-detail, further**: more levels (detail of a detail), a chart of the
   detail result, parameters asked before running a query. One level (built in
   2.2.0) is enough for now (2026-11-24).
7. **Schema browser**: a second tab next to the query tree with schemas → tables →
   columns and indexes, with sizes; double-click puts a name in the editor. *(medium)*
8. **Hide rows with this value**: a second right-click filter next to "Show only rows
   with", hiding the matching rows (state ≠ active). The filter bar already supports
   it (filterCond.exclude); only the menu item is left out. Not needed for now
   (2026-11-24). *(small)*

## Decided against

9. Report history and comparison of health reports: not needed.
10. Export as Markdown table or INSERT statements: QNibbler is a read tool.
11. Favourites (a personal star on queries, shown at the top of the tree): not needed
   (2026-11-24).
12. Several results side by side (result tabs): QNibbler stays a single-result tool
   (2026-11-24); master-detail covers the second grid.
