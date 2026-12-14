# Boost

A turbocharger forces more air into the engine than it would breathe on its own. More air allows more fuel, and more fuel makes more power. **Boost** is the pressure the turbo builds in the intake.

## Absolute and relative pressure

- **Absolute** pressure includes the atmosphere. At sea level the atmosphere is about 1013 hPa, so an absolute target of 2000 hPa is about 1 bar (14.5 psi) of boost.
- **Relative** or gauge pressure is measured above the atmosphere: 1000 hPa relative is about the same boost as 2013 hPa absolute at sea level.

Check which a table uses before changing it: the unit, the description and the stock values usually tell you (a table that never goes below about 1000 hPa is absolute).

## The parts of boost control

- **Targets**: what pressure to aim for, usually by rpm and requested load or torque.
- **Limits**: maximum pressure by rpm, by gear, by intake temperature, by altitude. The lowest applicable limit wins.
- **Wastegate control**: the wastegate lets exhaust gas bypass the turbine. Closing it makes more boost. The ECU drives it with a **duty cycle** (percent) from a base or pilot table, then corrects it with a **PID controller** (proportional, integral and derivative gains) that closes the gap between target and actual boost.
- **Protection**: overboost limits that cut power if pressure rises past a threshold, and limits on turbo speed or exhaust temperature where the ECU models them.

## Boost by gear

Many ECUs lower boost in low gears to protect the drivetrain and keep traction. A tune might raise boost only in the higher gears, or only above an rpm where the engine is already safe. tun3s's mission *4th gear and up* practises exactly that on the training car.

## Changing boost carefully

- Change targets and limits together, or the limit will hide your change.
- Small steps. Log every change and compare actual boost to the target.
- If actual boost overshoots or oscillates, the wastegate base duty or the PID gains need attention, not the target.
- More boost needs fuel and ignition to match: read *Fuelling and lambda* and *Ignition timing and knock*.

## Next

Read *Fuelling and lambda*.
