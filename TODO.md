# QNibbler – to do

Ideas agreed for later. Done items move to CHANGELOG.md. The numbers are for talking
about the items; a new item gets the next free number, a done item keeps its number free.

## To do

Items 1–4 are done in 2.15.0, item 5 in 2.16.0 (see CHANGELOG.md). Nothing agreed is
waiting.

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
