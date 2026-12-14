# Ignition timing and knock

The spark plug fires before the piston reaches the top of its stroke, because the mixture takes time to burn. How early it fires is the **ignition angle**, in degrees of crankshaft rotation before top dead centre (° or °CRK).

## More advance, more torque, up to a point

Firing earlier lets the burning mixture push harder on the piston, so torque rises. Fire too early, though, and the pressure peaks while the piston is still rising, and the unburnt mixture ahead of the flame can explode on its own. That explosion is **knock** (detonation): a metallic ping that hammers pistons and bearings.

The best angle is the earliest one that doesn't knock, limited by fuel quality, temperature, boost and the engine's design. At high load, turbo engines are almost always limited by knock, not by the angle of best torque.

## How ECUs manage knock

- **Knock sensors** on the block listen for the frequency knock makes.
- When a cylinder knocks, the ECU **retards** its timing (fires later) by a few degrees, then slowly adds the timing back.
- Many ECUs also **adapt**: if a car keeps knocking, they learn a lower baseline, or switch to a safer table for low-octane fuel.

So a log of knock retard per cylinder is the single best health check of a tune.

## Tables you'll meet

- Main ignition tables by rpm and load, sometimes several (one per fuel quality or per camshaft position).
- Corrections for intake and coolant temperature.
- Knock control: retard step, recovery rate, limits, and thresholds.
- Minimum and maximum timing limits.

## Changing timing carefully

- Change timing in small steps, a degree or less, and only where logs show the engine is not knocking.
- If a log shows knock retard in an area, **remove timing there** rather than raising thresholds or disabling knock control. tun3s's mission *pull timing where it knocks* practises this.
- Higher octane fuel resists knock; a tune made for one fuel is not safe on a lower one.

## Next

Read *Limiters*.
