# QNibbler – to do

Ideas agreed for later. Done items move to CHANGELOG.md.

## To do

- **Review of the built-in library, after 2.10.0**: per folder, every query's name,
  what it shows, its SQL, columns and units, NULL handling and sorting, versions, and
  overlap with others; Robert decides per query. *(medium)*
- **Report builder, later**: a tree picker for *Add queries…* (now a list with the
  folder path and a search); a heatmap colour scale legend in the HTML report. *(small)*

- **Storage treemap, later**: colour by index share (how much of a table's size is
  indexes) as a second choice next to dead rows. *(small)*
- **Heatmap, wide form**: a result with one column per value (e.g. Mon … Sun) as a
  heatmap without rewriting the query: the label column as rows, every numeric column
  as a heatmap column. *(small)*

## Long term

- **Master-detail, further**: more levels (detail of a detail), a chart of the
  detail result, parameters asked before running a query. One level (built in
  2.2.0) is enough for now (2026-11-24).
- **Schema browser**: a second tab next to the query tree with schemas → tables →
  columns and indexes, with sizes; double-click puts a name in the editor. *(medium)*
- **Hide rows with this value**: a second right-click filter next to "Show only rows
  with", hiding the matching rows (state ≠ active). The filter bar already supports
  it (filterCond.exclude); only the menu item is left out. Not needed for now
  (2026-11-24). *(small)*

## Decided against

- Report history and comparison of health reports: not needed.
- Export as Markdown table or INSERT statements: QNibbler is a read tool.
- Favourites (a personal star on queries, shown at the top of the tree): not needed
  (2026-11-24).
- Several results side by side (result tabs): QNibbler stays a single-result tool
  (2026-11-24); master-detail covers the second grid.
