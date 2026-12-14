# Logging and reading logs

A tune is a guess until a log confirms it. A **datalog** is a recording of channels the ECU reports while you drive: rpm, boost, lambda, ignition, knock retard and many more, sampled many times a second.

## Recording a good log

- Use a flash or logging tool that can log your ECU (MHD, bootmod3, a generic OBD logger, and many others). tun3s reads CSV logs from any of them.
- Log a **pull**: full throttle in one gear, usually 3rd or 4th, from low rpm to near the limit. Do it only where it is legal and safe: a closed road or a dynamometer.
- Log the channels that matter for what you changed: requested and actual boost, lambda target and actual, ignition angle and knock retard per cylinder, intake temperature, throttle and torque.
- Keep conditions comparable between logs: same gear, same fuel, similar temperatures.

## Reading a log

Open it with `tun3s log FILE.csv`, or `Space f l` in a workspace. Move the cursor with `h` `l`; the inspector shows every channel's value at that moment.

Questions to ask of every pull:

- **Does actual follow target?** Boost and lambda should track their targets. Large gaps mean a limit, a hardware problem or a control problem.
- **Is there knock retard?** Where, at what rpm and load, and on which cylinders?
- **Are any limits or protections active?** A sudden drop in torque or boost is often a limiter.
- **Is it smooth?** Oscillating boost or timing points at control gains or a stepped table.

## Logs on tables: the overlay

In a workspace, `o` overlays a log on the open table: each cell shows how many samples fell in it (hits), how long the engine spent there (dwell), or the mean of a channel. Cells with no samples show `·`. This answers the key question before a change: **does the engine actually use these cells?** Change cells the logs show the engine visits, and check after the change that they behave.

## Next

Read *Making a change safely*.
