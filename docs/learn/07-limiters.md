# Limiters

Limiters keep the engine and car inside safe or legal bounds. They are usually scalars or small curves, easy to find and easy to change, and they are also the parameters that most need respect.

## Rev limiter

The maximum engine speed. When the engine reaches it, the ECU cuts fuel, spark or throttle. There is often a **soft** limit (a gentle reduction) a little below a **hard** limit (a cut). Some ECUs have one limit per gear, or a lower limit when the engine is cold.

The rev limit protects the valvetrain and the bottom end. Raising it gains little on most engines: power usually falls away before the limit. Don't raise it beyond what the engine's parts are known to survive.

## Speed limiter

The maximum road speed, often set for the tyres or by regulation. It can be a scalar or a curve by gear.

## Torque limiters

Caps on requested or delivered torque, often by gear and rpm, and limits that protect the clutch, gearbox and driveshafts. See *Torque-based engine management*: they are the reason raising boost alone often changes nothing.

## Other limits

- Boost, load and air-mass limits.
- Temperature protection: limits on exhaust temperature, intake temperature, coolant and oil temperature, that reduce power when exceeded.
- Launch control and flat-shift limits, where present.

## Changing limiters

- A limit is a promise to the hardware. Know what it protects before changing it.
- Change one limit at a time and log the result.
- In tun3s, a parameter you don't want to touch by accident can be **locked** (palette: *lock*), and the inspector shows each parameter's allowed range from the definition; edits outside it are refused unless you add `!`.

## Next

Read *Logging and reading logs*.
