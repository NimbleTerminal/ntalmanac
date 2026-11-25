# NOAA tide stations

NOAA CO-OPS harmonic tide stations, retrieved 2026-11-24 from the NOAA CO-OPS metadata API (mdapi) by `cmd/ntstations` (`task stations:update`).
Heights are meters; datum levels are relative to each station's station datum (STND), except at the stations without published datums, whose only level is MSL.

## URLs

- Station list: `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations.json?type=harcon`
- Harmonic constituents, per station: `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/harcon.json?units=metric`
- Datums, per station: `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}/datums.json?units=metric`
- Station metadata, for the test data of 8469198 only: `https://api.tidesandcurrents.noaa.gov/mdapi/prod/webapi/stations/{id}.json`

## Counts

- Listed: 1374
- Packed: 1369
  - MSL-only (no published datums): 51
- Skipped: 5
- Pack SHA-256: `aea42fdb962bd19ce3a4bae5b54935345ddb325bbfc667f4d4d3f1020554eb76`

## Provenance and licence

| Group | Stations | Operator or programme | Status |
|---|---|---|---|
| US states and territories | 1345 | COASTAL, COASTAL,Baruch, CaroC, FLDEP, Global, Global,COASTAL, Global,CaroC, Global,FLDEP, Global,StChas, Global,TOPEX, Global,USACE, Hydro, Hydro,COASTAL, Hydro,FLDEP, Hydro,USACE, NCDPSEM, NWLON, NWLON,COASTAL, NWLON,Global,NWS, NWLON,Global,USACE, NWLON,NWLORTS,PORTS, NWLON,PORTS, NWLORTS, NWLORTS,COASTAL, NWLORTS,TCOON, PORTS, PORTS,Global, PORTS,Hydro, PORTS,TCOON, PORTS,USACE, StChas, TCOON, USACE, VDatum | NOAA CO-OPS; U.S. Government work, 17 U.S.C. § 105 |
| (not stated) | 1732417 Fare Ute Point; 9991475 Guayaquil | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| American Samoa | 1770000 Pago Pago, American Samoa | NWLON | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Antigua and Barbuda | 9761115 Barbuda | COASTAL | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Bahamas | 9710441 Settlement Point | Global | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Bermuda | 2695535 Bermuda Biological Station; 2695540 Bermuda, St. Georges Island | Global | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Costa Rica | 9684403 PUNTARENAS, COSTA RICA | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Ecuador | 9991474 La Libertad; 9992401 San Cristobal, Galapagos Islands | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| El Salvador | 9640507 La Union | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| FM | 1840000 CHUUK, MOEN ISLAND, E. CAROLINE ISLANDS; 1841367 Malakal Harbor, Palau Island | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Fiji | 1910000 SUVA, SUVA HARBOR | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Guatemala | 9635000 Puerto Quetzal (San Jose) | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Honduras | 9650593 Puerto Cortes | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Indonesia | 6835001 Djkarta | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Mexico | 9500966 Madero, Tampico Harbor, Mexico; 9504651 SALINA CRUZ; 9507601 GUAYMAS | Hydro,NWS | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Nicaragua | 9662957 Puerto Corinto | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| Panama | 9812501 BALBOA, CANAL ZONE (PACIFIC); 9817583 Cristobal (Colon), Panama Canal | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |
| United Kingdom | 2431000 Diego Garcia | not stated | Served by NOAA CO-OPS; status of the underlying observations not stated |

## Stations without published datums

NOAA publishes harmonic constituents for these stations but no datums, so they are packed with MSL as their only level: their heights are relative to mean sea level, and their station datum is unknown.

| ID | Name | State |
|---|---|---|
| 8454658 | NARRAGANSETT PIER | RI |
| 8459449 | VAILS BEACH, BLOCK IS. SOUND | RI |
| 8459479 | SANDY POINT, BLOCK IS, SOUND | RI |
| 8510321 | MONTAUK POINT LIGHT | NY |
| 8511171 | THREEMILE HARBOR ENTRANCE | NY |
| 8517276 | COLLEGE PT, FT. OF 110TH ST, LI | NY |
| 8518903 | SPUYTEN DUYVIL CK, ENT., HUDSON R, | NY |
| 8518905 | RIVERDALE, HUDSON RIVER | NY |
| 8519024 | FORT WADSWORTH, STATEN ISLAND | NY |
| 8531232 | SOUTH AMBOY  RARITAN RIVER | NJ |
| 8572342 | ST. MICHAELS, MILES RIVER | MD |
| 8632366 | CAPE CHARLES HBR (U.S. G. WHARF) | VA |
| 8637289 | NEW POINT | VA |
| 8637590 | NEW POINT, COMFORT SHOAL | VA |
| 8638421 | BURWELL BAY, JAMES RIVER | VA |
| 8670681 | BULL STREET, SAVANNAH RIVER | GA |
| 8670893 | PALMER JOHNSON SHIPYARD, WILMINGTON R. | GA |
| 8720012 | CUT 2N FRONT RANGE, ST MARYS RIVER ENTR | FL |
| 8721020 | DAYTONA BEACH (OCEAN) | FL |
| 8721608 | CANAVERAL HARBOR ENTRANCE | FL |
| 8722706 | BOYNTON BEACH | FL |
| 8728949 | Richardson Hammock, St. Joseph Bay | FL |
| 8729738 | UPPER BLACKWATER RIVER | FL |
| 8744284 | KEESLER AFB, BACK BAY OF BILOXI | MS |
| 8744663 | Tchoutacabouffa River Entrance | MS |
| 8760849 | VENICE, GRAND PASS | LA |
| 8761720 | GRAND ISLE | LA |
| 8764311 | Eugene Island | LA |
| 8771081 | Sabine Offshore | TX |
| 9414305 | NORTH POINT, PIER 41, S.F.BAY | CA |
| 9414501 | REDWOOD CREEK,C.M. NO. 8,S.F.BAY | CA |
| 9448601 | YOKEKO POINT | WA |
| 9452584 | Muir Inlet, Glacier Bay | AK |
| 9454571 | STOREY ISLAND NORTH SIDE | AK |
| 9454729 | PT. PERRY, PERRY ISLAND | AK |
| 9454952 | SOUTHERN BLACKSTON BAY (INSIDE) | AK |
| 9455824 | MOOSE POINT | AK |
| 9457393 | Dovolno Point, Kizhuyak Bay | AK |
| 9457728 | Uyak | AK |
| 9458665 | WEST END, SUTWIK ISLAND | AK |
| 9465123 | PYRITE POINT, BRISTOL BAY | AK |
| 9465173 | HIGH ISLAND, BRISTOL BAY | AK |
| 9465234 | NORTH END, HAGEMEISTER ISLAND | AK |
| 9465249 | ESTUS POINT, HAGEMEISTER STRAIT | AK |
| 9468283 | Akeftapak, St. Lawrence Island | AK |
| 9497649 | PRUDHOE BAY #2 | AK |
| 9497778 | CROSS ISLAND, (DINKUM SANDS) | AK |
| 9635000 | Puerto Quetzal (San Jose) | Guatemala |
| 9650593 | Puerto Cortes | Honduras |
| 9662957 | Puerto Corinto | Nicaragua |
| 9751567 | BENNER BAY | PR |

## Skipped stations

| ID | Name | State | Reason |
|---|---|---|---|
| 1778000 | APIA, W. SAMOA | AS | datum MLLW is 1.610 m from MSL, more than 1.5 × the 0.821 m sum of amplitudes |
| 8417144 | Augusta, MCRR Bridge, Kennebec River | ME | tide: datums payload has no "MSL" datum |
| 9419551 | Requa Dock | CA | tide: datums payload has no "MSL" datum |
| 9441644 | Taholah | WA | tide: datums payload has no "MSL" datum |
| 9465149 | King Salmon Air Base, Naknek River | AK | tide: datums payload has no "MSL" datum |
