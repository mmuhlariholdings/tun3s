# Making a change safely

Every change follows the same loop: **read, change a little, check, record**. tun3s is built around it.

## 1. Read before you change

- Know what the parameter does. Read its description and the inspector's *What is this?*, and the articles in this help centre.
- Know where the engine runs. Overlay a log on the table (`o`) and change the cells it visits.
- Note the stock value. `4` shows stock in a table; the start screen lists every change from stock.

## 2. Change a little

- Small steps. A few percent of boost or a degree of timing is a step; ten percent is a leap.
- One idea per revision, so a problem can be traced to one change.
- Keep tables smooth: change a region, not a single cell, and use `i` (interpolate) and `S` (smooth).

## 3. Check

- Review before saving: the start screen and `Space f r` (revisions) show what changed.
- Export (`Space f e`) shows a diff summary and the checksum status, and refuses a ROM of the wrong size.
- Flash with your usual tool, which corrects the checksum, then **log the same pull** as before and compare: did actual follow target, is there knock, did a limiter step in?

## 4. Record

Save a revision (`Ctrl+S`) with a message that says what and why. In a workspace every revision is kept, so any earlier state is one step away, and `flashed-DATE` tags (from `f` in the export dialog) mark what was actually in the car.

## Things tun3s will never do

tun3s edits files. It does not flash ECUs, correct checksums for specific ECUs, or check whether a tune is safe for your engine. Those judgements stay with you and your flash tool. When in doubt, go back to stock, the one calibration known to work.

## Next

Read *Your first session in tun3s*, or try a mission: they run on a training car, so nothing real is at risk.
