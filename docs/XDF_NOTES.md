# XDF format — working notes

XDF is TunerPro's XML definition format. There is no formal public schema, so these notes are what we expect to find. **Every item marked ⚠ must be checked against the user's real XDF files during M1.** Run `tun3s defcheck` on them and add any new element or attribute to the parser and to these notes.

## Top-level structure (expected)

```xml
<XDFFORMAT version="1.70">
  <XDFHEADER>
    <flags>0x1</flags>
    <deftitle>...</deftitle>
    <description>...</description>
    <BASEOFFSET offset="0" subtract="0" />
    <DEFAULTS datasizeinbits="16" sigdigits="2" outputtype="1"
              signed="0" lsbfirst="1" float="0" />
    <REGION type="0xFFFFFFFF" startaddress="0x0" size="0x400000" ... />
    <CATEGORY index="0x0" name="Boost" />
    ...
  </XDFHEADER>

  <XDFCONSTANT uniqueid="0x1234" flags="0x0">
    <title>Overboost limit</title>
    <description>...</description>
    <CATEGORYMEM index="0" category="1" />
    <EMBEDDEDDATA mmedaddress="0x1A2B3C" mmedelementsizebits="16"
                  mmedtypeflags="0x0" />
    <units>hPa</units>
    <decimalpl>0</decimalpl>
    <rangelow>0</rangelow><rangehigh>3000</rangehigh>
    <MATH equation="X*0.1"><VAR id="X" /></MATH>
  </XDFCONSTANT>

  <XDFFLAG uniqueid="0x...">
    <title>...</title>
    <EMBEDDEDDATA mmedaddress="0x..." mmedelementsizebits="8" />
    <mask>0x01</mask>
  </XDFFLAG>

  <XDFTABLE uniqueid="0x..." flags="0x...">
    <title>Boost target</title>
    <CATEGORYMEM index="0" category="1" />
    <XDFAXIS id="x" uniqueid="0x0">
      <EMBEDDEDDATA mmedaddress="0x..." mmedelementsizebits="16"
                    mmedmajorstridebits="0" mmedminorstridebits="0" />
      <indexcount>12</indexcount>
      <units>%</units>
      <embedinfo type="3" linkobjid="0x..." />   <!-- ⚠ linked axis -->
      <MATH equation="X/100"><VAR id="X" /></MATH>
    </XDFAXIS>
    <XDFAXIS id="y"> ... <LABEL index="0" value="2000" /> ... </XDFAXIS>
    <XDFAXIS id="z">
      <EMBEDDEDDATA mmedaddress="0x..." mmedelementsizebits="16"
                    mmedrowcount="16" mmedcolcount="12"
                    mmedmajorstridebits="0" mmedminorstridebits="0"
                    mmedtypeflags="0x..." />
      <units>hPa</units><decimalpl>0</decimalpl>
      <min>0</min><max>3000</max>
      <MATH equation="X"><VAR id="X" /></MATH>
    </XDFAXIS>
  </XDFTABLE>
</XDFFORMAT>
```

## Semantics to implement

| Item | Interpretation | Confidence |
|---|---|---|
| Numeric attributes | May be decimal or `0x` hex; parse both | High |
| `BASEOFFSET offset/subtract` | Effective addr = `mmedaddress + offset` (or `- offset` when `subtract=1`) | ⚠ Medium |
| `DEFAULTS` | Fallback layout when an element omits attributes | High |
| `mmedtypeflags` bits | Expected: `0x01` signed, `0x02` LSB-first (little-endian), `0x04` column-major, `0x10000` float | ⚠ **Low: verify each bit with known tables** |
| `mmedmajorstridebits` / `minorstridebits` | Extra bits between rows or elements; `0` means packed. Negative values may occur. | ⚠ Medium |
| `XDFAXIS id="z"` | The table's data grid | High |
| `LABEL index/value` | Static axis breakpoints when no embedded axis data exists | High |
| `embedinfo type=…` + `linkobjid` | The axis reads its values from another table or constant by `uniqueid` | ⚠ Medium |
| `MATH equation` | Forward conversion raw → engineering; `X` = raw value; other `VAR`s may reference other parameters (⚠ support as read-only at first) | Medium |
| `CATEGORYMEM category` | Index into header `CATEGORY` list; check whether it is 0- or 1-based ⚠ | Low |
| `rangelow/rangehigh`, `min/max` | Engineering-unit bounds, used for edit validation | Medium |
| `decimalpl` | Display precision | High |
| `flags` on XDFTABLE | Unknown bitfield; preserve but ignore ⚠ | Low |

## Verification approach (M1)

1. **Fixture generator.** `tools/fixturegen` writes synthetic XDF + bin pairs where every value is known. This covers each layout combination: 8/16/32 bits, signed, endianness, row- or column-major, strides, linked axes and label axes.
2. **Real-file smoke test (local only).** Real XDFs and bins from the user's cars live outside the repo (`$TUN3S_REAL_FIXTURES`). A test lists every parameter and compares a sample of values with numbers the user reads off TunerPro by hand (`testdata/real-expectations.yaml`, gitignored).
3. Every unknown element or attribute is logged with its count at the end of `defcheck`, so gaps show up.

## What M1 implements

`infra/xdf` reads XDFs with the interpretations below. Each ⚠ row in the table above is still unverified: these are the choices the loader makes until real files confirm or correct them (SPEC open question 9). `tun3s defcheck` reports anything it skips.

- **XML.** The reader is lenient (a bare `&` is accepted) and decodes `ISO-8859-1` and `windows-1252` as well as UTF-8. A file with no encoding declaration that isn't valid UTF-8 is read as `windows-1252`: TunerPro writes it without a declaration (a degree sign arrives as the byte `0xB0`). A file with a NUL byte near the start, or that doesn't open with a tag, is refused as binary data (usually a ROM passed where the XDF belongs).
- **Type flags** ⚠. `0x01` signed, `0x02` LSB-first, `0x04` column-major, `0x10000` float. When `mmedtypeflags` is present it decides all of these; when it is absent, the `DEFAULTS` `signed`, `lsbfirst` and `float` attributes apply. The element size falls back to `DEFAULTS datasizeinbits`, then 8.
- **Addresses** ⚠. `mmedaddress + offset`, or `- offset` when `BASEOFFSET subtract="1"`.
- **Categories** ⚠. `CATEGORYMEM category="N"` refers to the Nth header `CATEGORY` (1-based). A number with no matching category gives a `category` warning.
- **Strides** ⚠. Extra bits, not total bits: the minor stride follows each element, the major stride follows each row (each column for column-major data). Negative strides are accepted; strides must keep every element on a byte boundary, otherwise `defcheck` reports a `layout` error.
- **Counts.** The `z` axis `mmedrowcount`/`mmedcolcount` win; otherwise an axis's `indexcount`; otherwise the number of `LABEL`s; otherwise 1. ⚠ One exception, not verified against TunerPro: when the data has `mmedrowcount="N"` and no `mmedcolcount`, the y axis's `indexcount` is 1 and the x axis's is N, the table is read as 1×N, as its axes say. Some generated XDFs store axis breakpoints this way, and reading them as N×N broke every table linked to them.
- **Axis sources** ⚠. In order: a nonzero `linkobjid` links the axis to another parameter; an `EMBEDDATA mmedaddress` reads breakpoints from the ROM; `LABEL`s give fixed text; otherwise the breakpoints are 0…n-1. A linked axis takes the target table's values in storage order (their count must equal the axis count) or a scalar's single value. It uses its own `decimalpl` if set, else the target's.
- **Equations.** Forward only in M1 (ADR-0008). Functions: `abs`, `sqrt`, `log` (natural), `exp`, `pow`, `min`, `max`, and `^`. A `VAR` other than `X` parses, but the parameter can't be read yet and is read-only.
- **Read-only.** A constant or non-monotonic equation (for example `(X-128)^2`) makes the parameter read-only; `defcheck` lists it as info.
- **IDs.** `xdf:0x<uniqueid in lowercase hex>`, or `xdf:h<fnv32 of the title>` when `uniqueid` is missing. The first parameter with a given ID wins; later ones give a `duplicate-id` error.
- **Kept but ignored.** `flags` on `XDFTABLE`/`XDFCONSTANT`, `DATATYPE`, `UNITTYPE`, `OUTPUTTYPE`, `DALINK`, header `FLAGS`, `FILEVERSION` and `AUTHOR` are kept on the parameter and are not counted as unknown. Anything else unrecognised is counted and listed by `defcheck`.

## Licensing note

Third-party XDFs and stock bins may be copyrighted or licensed (for example, XDFs distributed by MHD or DS1 communities, or ECU vendor software). **Never commit them.** All committed test data must be synthetic.
