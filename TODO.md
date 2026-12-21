# QNibbler – to do

Ideas agreed for later. Done items move to CHANGELOG.md. The numbers are for talking
about the items; a new item gets the next free number, a done item keeps its number free.

## To do

1. **Report builder, later**: a tree picker for *Add queries…* (now a list with the
   folder path and a search): folders to open and close, a tick on a folder adds all
   its queries, the search filters the tree. The list is fine for now (2026-12-16); maybe
   later. *(small)* — The heatmap legend in the HTML report: done in 2.14.0.

2. **Storage treemap, later**: colour by index share (how much of a table's size is
   indexes) as a second choice next to dead rows. *(small)*
3. **Heatmap, wide form**: a result with one column per value (e.g. Mon … Sun) as a
   heatmap without rewriting the query: the label column as rows, every numeric column
   as a heatmap column. *(small)*

4. **QNReporter, later**: *Import* of a `.qnr` file in QNibbler (its queries added to the
   library with new numbers, the report linked to them: the safe way to share a report
   with a colleague); `--summary FILE` with the counts as JSON for a monitoring system.
   *(small)*
5. **Optional clauses in a query** *(idea, still being thought over, 2026-12-15)*: a part
   of the SQL in brackets is only used when its parameter is given:

   ```sql
   select usename, datname, state, query
   from pg_stat_activity
   [where usename = {username}]
   ```

   At run time a small box asks for the values. A value fills `{username}` safely (as
   with detail queries) and the brackets go; an empty value removes the whole bracketed
   part, so the query shows everything. Worked out so far:
   - several optional parts: `where true [and usename = {username}] [and datname = {database}]`
   - a `{name}` outside brackets is required; the box does not run without it
   - the box remembers the last values per query; Enter runs, Esc cancels
   - Run on click shows the box; automatic Refresh reuses the last values
   - History keeps the SQL as it ran; reports and the Advisor keep skipping such queries
   - **open: the notation.** `[ … ]` (only when it holds a `{name}`, never inside quotes or
     comments) clashes only with an array index that is a parameter, `tags[{n}]`;
     `[[ … ]]` never clashes (as in Metabase); `/*[ … ]*/` also runs unchanged in psql.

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
