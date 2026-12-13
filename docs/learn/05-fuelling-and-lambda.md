# Fuelling and lambda

Petrol burns completely at about 14.7 parts of air to 1 of fuel by mass. That ratio is called **stoichiometric**, and modern ECUs express mixture as **lambda (λ)**: actual air–fuel ratio divided by the stoichiometric one.

| λ | Mixture |
|---|---|
| 1.00 | Stoichiometric: what the catalytic converter needs at light load |
| below 1 (e.g. 0.85) | Rich: extra fuel |
| above 1 | Lean: extra air |

## Why rich under load

At high load, engines usually run richer than λ 1. The extra fuel cools the combustion chamber and the exhaust, and helps resist knock. Running lean at high load raises temperatures and can damage pistons, valves and the turbo. **What λ is safe depends on the engine and fuel: follow known-good values for your engine, never a number from a general article.**

## How the ECU fuels

1. It measures or models the air entering each cylinder (from a mass airflow sensor, or from manifold pressure and temperature).
2. It looks up a **lambda target** for the conditions, often from a table by rpm and load, plus enrichment for component protection when temperatures are modelled high.
3. It calculates the fuel needed for that air and target, then the **injector pulse**: how long, or with how much pressure, to open each injector. Injector size, dead time (the delay before an injector actually opens) and fuel pressure all enter here.
4. **Closed loop**: an oxygen sensor (lambda probe) measures the actual mixture, and the ECU trims fuel to meet the target. Long-term trims learn from it.

## What tuning changes

- **Lambda targets**, often only at high load.
- **Component protection** limits and enrichment.
- **Injector data**, when injectors are changed: flow rate, dead time. Wrong injector data makes every other number wrong.
- **Fuel pressure targets** on direct-injection engines.

## Reading fuelling in a log

Log the lambda target and actual lambda together. They should track each other closely. If actual is leaner than target under load, stop and find out why before going further: fuel pump, injectors or a wrong scaling. tun3s's overlay can show the average deviation between two channels on a table (`O` → value and target channels).

## Next

Read *Ignition timing and knock*.
