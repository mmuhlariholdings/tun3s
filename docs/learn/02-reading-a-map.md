# Reading a map

Most of tuning is reading and changing tables. A table answers one question for every combination of conditions, such as "what boost should the engine aim for at this rpm and this load?".

## Axes

A 2D table has two axes:

- The **row axis** runs down the side. In tun3s it is labelled with its unit and `↓`, for example `rpm ↓`.
- The **column axis** runs across the top, labelled with `→`, for example `load (%) →`.

Each cell is the answer for its row and column. In a boost target table, the cell at row 3000 rpm and column 80 % is the boost the ECU aims for at 3000 rpm and 80 % load.

A 1D table, or curve, has one axis: a list of values, one for each point. A gear-by-gear limit is a curve with the gear on its axis.

Axis values are called **breakpoints**. They don't have to be evenly spaced: manufacturers put more breakpoints where the engine is used most.

## Units

Every value has a unit, and reading the unit first avoids most mistakes:

| Unit | Meaning |
|---|---|
| rpm | Engine speed, revolutions per minute |
| hPa, mbar, kPa, psi | Pressure. 1000 hPa = 1000 mbar = 100 kPa ≈ 14.5 psi. Boost tables may be absolute (including the atmosphere's ~1013 hPa) or relative ("gauge") |
| % | Load, throttle or duty, depending on the table |
| λ (lambda) | Air–fuel ratio relative to the chemically correct mixture: 1.0 is correct, below 1 is rich, above 1 is lean |
| °, °CRK | Ignition angle in degrees of crankshaft rotation, usually before top dead centre |
| Nm | Torque |
| °C | Temperature |

## Between breakpoints: interpolation

The engine is rarely exactly at a breakpoint. At 3250 rpm, halfway between the 3000 and 3500 rows, the ECU uses a value halfway between them. This is **interpolation**. It means:

- Changing one cell also affects the area around it, fading out towards the neighbouring breakpoints.
- A sudden step between neighbouring cells becomes a sudden change in how the car drives. Smooth tables drive smoothly. tun3s's `S` smooths a selection, and `P` plots a row so steps are easy to see.

Beyond the last breakpoint, ECUs usually hold the last value rather than extending the trend.

## Reading the colours

tun3s colours each table as a heatmap: low values cool, high values warm. Changed cells are underlined, so you can see your work without relying on colour. Press `2` to show the change from stock (Δ), `3` for the change in percent and `4` for the stock value itself.

## Next

Read *Torque-based engine management*: in modern ECUs, many tables only make sense once you know the torque model.
