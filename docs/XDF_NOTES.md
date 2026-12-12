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

## Licensing note

Third-party XDFs and stock bins may be copyrighted or licensed (for example, XDFs distributed by MHD or DS1 communities, or ECU vendor software). **Never commit them.** All committed test data must be synthetic.
