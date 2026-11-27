# QNibbler – to do

Ideas agreed for later. Done items move to CHANGELOG.md.

## To do

- (nothing at the moment)

## To discuss (ideas of 2026-11-24, not decided yet)

- **Who blocks whom**: the blocking chains as a tree (101 blocks 205, which blocks 310
  and 312), root cause on top, right-click to cancel/terminate it. *(medium)*
- **Server pulse**: a small live panel with sparklines (connections, transactions per
  second, cache hit %, waiting locks, replication lag), kept in memory only while it is
  open. *(medium)*
- **Storage treemap**: a chart type with tables as blocks sized by disk space, grouped
  by schema, coloured by bloat or dead rows. *(small–medium)*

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
