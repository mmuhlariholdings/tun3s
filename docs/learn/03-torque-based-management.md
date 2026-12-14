# Torque-based engine management

Older ECUs translated the accelerator pedal directly into throttle opening, and the throttle decided how much air came in. Most ECUs since the early 2000s work the other way round: they think in **torque**.

## The request chain

1. **The driver asks for torque.** A pedal map turns pedal position and rpm into a requested torque, in Nm or percent.
2. **Other systems can ask too, or limit it**: traction control, the gearbox during a shift, cruise control, protection for the clutch or gearbox, temperature protection.
3. **The ECU arbitrates.** It takes the requests and limits and decides on one torque to deliver. The lowest limit usually wins.
4. **The ECU works out how to make that torque**: how much air (throttle and boost), which ignition angle and how much fuel.

## What that means for tuning

- **Raising one thing rarely raises power on its own.** If you raise boost but a torque limit is still in place, the ECU will close the throttle or lower boost to keep torque at the limit. Tuners call the parameters that cap torque **torque limiters**, and they are usually the first thing changed.
- **The torque model must stay plausible.** The ECU estimates actual torque from air mass and ignition. If its estimate and the request disagree badly, it may correct, limit or log a fault.
- **Limits often vary by gear**, so the car is gentler in first gear and on the gearbox. Look for tables with gear on an axis.

## Typical families of tables

- Pedal maps (pedal → requested torque)
- Torque limits (by rpm, by gear, for protection)
- Torque-to-air or torque-to-load conversion (how much air a torque needs)
- Load or air-mass targets and their limits
- Boost targets, which follow from the load target

Names differ between manufacturers and definitions. tun3s's *What is this?* in the inspector guesses a parameter's family from its name, unit and axes, and always says when it is guessing.

## Next

Read *Boost* for how a turbocharged engine reaches its air target.
