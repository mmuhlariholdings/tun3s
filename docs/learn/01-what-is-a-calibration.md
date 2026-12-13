# What an ECU calibration is

The engine control unit (ECU) is a small computer that decides, many times a second, how much air, fuel and spark the engine gets. Its program is the same for every car of a model. What makes one car behave differently from another is the **calibration**: thousands of numbers the program reads.

## Program and data

An ECU's memory holds two kinds of thing:

- **Code**: the instructions the processor runs. Tuners almost never change it.
- **Calibration data**: tables and single values the code looks up. "Target boost at 3000 rpm and 80 % load" is one number in one table. Tuning means changing these numbers.

A file read out of an ECU, or downloaded by a flash tool, is called a **ROM**, **bin** or **image**. It is just bytes: nothing in it says where the boost table is or what its numbers mean.

## Definitions

A **definition** is the map of the ROM. It says, for each parameter, where it lives (its address), how its bytes are stored (8, 16 or 32 bits, byte order, signed or not), and how to turn the stored number into a real one with a unit (an equation such as `X * 0.1` for °C). TunerPro's XDF files are definitions, and tun3s reads them.

With a definition, a ROM becomes readable: a table of boost targets in hPa against rpm and load, instead of a run of hexadecimal.

## Kinds of parameter

- **Scalars** (constants): one value, such as a rev limit.
- **Flags**: on or off, stored as a bit in a byte, such as a feature switch.
- **Tables** (maps): a grid of values with an axis on each side. A 1D table (a curve) has one axis; a 2D table has two, such as rpm down the side and load across the top.

## Stock and tuned

The **stock** ROM is the calibration the car left the factory with. Keeping an untouched copy matters: it is the reference you compare every change against, and the way back if something goes wrong. tun3s copies the files you import into a workspace read-only and never writes them; every change you make is saved as a new revision.

## Checksums

Most ECUs check that their data hasn't been corrupted, using a checksum: a number computed from the data. Change a value and the checksum no longer matches. Flash tools such as MHD, bootmod3 or a bench tool correct it when they write the ROM. tun3s does not correct checksums for specific ECUs (ADR-0007): every export tells you the checksum status, and your flash tool does the rest.

## Next

Read *Reading a map* to learn how tables, axes and units work.
