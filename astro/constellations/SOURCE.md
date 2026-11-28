# IAU constellation boundary table

`astro.ParseConstellationTable` accepts the four columns of `data.dat` from N. G. Roman, *Identification of a Constellation from a Position*, PASP 99, 695 (1987), CDS catalog VI/42. Coordinates are B1875.0. The catalog credits Barry Rappaport with digitizing Delporte’s 1930 boundaries. [Paper](https://doi.org/10.1086/132034) · [Original catalog ReadMe](https://vizier.cfa.harvard.edu/ftp/cats/VI/42/ReadMe)

On 2026-11-28 we compared the original CDS file from the CfA mirror against the Astropy copy retrieved on 2026-11-25. After stripping the Astropy comment and parsing the three decimal coordinates, all 357 rows matched, including their order and constellation abbreviations.

| File | SHA-256 |
| --- | --- |
| [CDS VI/42 data.dat](https://vizier.cfa.harvard.edu/ftp/cats/VI/42/data.dat) | `daf9e2b39ec57446d862a445276ae2ea50490ee455540972906098f5f9187957` |
| [Astropy constellation_data_roman87.dat](https://raw.githubusercontent.com/astropy/astropy/main/astropy/coordinates/data/constellation_data_roman87.dat) | `17407174f8d1e2771e4e693bc007d542b69ae0b604cec311774c7e91e146f196` |

**Distribution decision.** The original ReadMe gives authorship and file format but no public-domain dedication. VizieR’s metadata points to its general license page. NASA lists the paper’s distribution as “Public” and its copyright as “Other”. These records leave the status of the table itself unresolved. Callers supply their own local copy. [VizieR catalog metadata](https://vizier.cfa.harvard.edu/viz-bin/asu-tsv?-source=VI/42&-out.max=1) · [NASA record 19870064567](https://ntrs.nasa.gov/citations/19870064567)

Set `NTALMANAC_CONSTELLATIONS=/absolute/path/to/data.dat` when running `go test ./astro` to exercise the catalog checks. The default suite tests lookup and parser behavior with synthetic rows.
