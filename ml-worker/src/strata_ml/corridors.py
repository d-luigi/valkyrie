"""Full 8-state North East India (NER) corridor and flood-basin definitions (Phase 1 -> Phase 4)."""

from dataclasses import dataclass
from typing import Dict, List, Tuple


@dataclass(frozen=True)
class Waypoint:
    name: str
    lat: float
    lon: float
    highway_name: str
    hotspot_weight: float


@dataclass(frozen=True)
class CorridorSpec:
    id: str
    name: str
    state_region: str
    primary_hazard: str  # "landslide" | "flood" | "both"
    center_lon: float
    center_lat: float
    zoom: float
    h3_resolution: int
    k_ring: int
    description: str
    waypoints: List[Waypoint]
    road_polyline: List[Tuple[float, float]]
    river_polyline: List[Tuple[float, float]]
    fault_polyline: List[Tuple[float, float]]


NH10_SIKKIM = CorridorSpec(
    id="nh10-sikkim",
    name="NH-10 Teesta-Sikkim Landslide Corridor",
    state_region="Sikkim / Kalimpong",
    primary_hazard="landslide",
    center_lon=88.525,
    center_lat=27.145,
    zoom=10.3,
    h3_resolution=8,
    k_ring=2,
    description="Steep Himalayan gorge highway along the Teesta River from Sevoke through Rangpo and Singtam to Gangtok.",
    waypoints=[
        Waypoint("Sevoke Gorge", 26.885, 88.472, "NH-10", 0.55),
        Waypoint("Kalijhora Slide Zone", 26.942, 88.458, "NH-10", 0.78),
        Waypoint("Birik Dara", 27.005, 88.442, "NH-10", 0.86),
        Waypoint("Teesta Bazaar", 27.072, 88.431, "NH-10", 0.72),
        Waypoint("Melli Bridge", 27.081, 88.453, "NH-10", 0.65),
        Waypoint("Rangpo Checkpost", 27.176, 88.532, "NH-10", 0.84),
        Waypoint("Singtam Industrial Valley", 27.234, 88.497, "NH-10", 0.92),
        Waypoint("Ranipool Slope", 27.291, 88.590, "NH-10", 0.74),
        Waypoint("Gangtok Approach", 27.331, 88.614, "NH-10", 0.60),
    ],
    road_polyline=[
        (88.472, 26.885), (88.458, 26.942), (88.442, 27.005), (88.431, 27.072),
        (88.453, 27.081), (88.532, 27.176), (88.497, 27.234), (88.590, 27.291), (88.614, 27.331),
    ],
    river_polyline=[
        (88.476, 26.880), (88.462, 26.945), (88.445, 27.008), (88.433, 27.074),
        (88.456, 27.084), (88.534, 27.178), (88.494, 27.236), (88.522, 27.305),
    ],
    fault_polyline=[(88.420, 26.920), (88.465, 27.040), (88.505, 27.185), (88.560, 27.310)],
)

ASSAM_SUBBASIN = CorridorSpec(
    id="assam-kaziranga-subbasin",
    name="Assam Brahmaputra-Kopili Flood Sub-Basin",
    state_region="Assam",
    primary_hazard="flood",
    center_lon=92.820,
    center_lat=26.460,
    zoom=9.1,
    h3_resolution=7,
    k_ring=2,
    description="Brahmaputra and Kopili alluvial floodplains spanning Morigaon, Nagaon, and Kaziranga along NH-27/NH-37.",
    waypoints=[
        Waypoint("Jagiroad Kopili Edge", 26.130, 92.200, "NH-27", 0.58),
        Waypoint("Morigaon Beel Basin", 26.252, 92.340, "SH-3", 0.90),
        Waypoint("Raha Kopili Confluence", 26.225, 92.515, "NH-27", 0.86),
        Waypoint("Nagaon Lowland", 26.348, 92.685, "NH-37", 0.68),
        Waypoint("Kaliabor Flood Plain", 26.535, 92.935, "NH-37", 0.78),
        Waypoint("Jakhalabandha Terrace", 26.585, 92.995, "NH-37", 0.64),
        Waypoint("Kaziranga Central Range", 26.645, 93.360, "NH-37", 0.94),
        Waypoint("Bokakhat Riverbank", 26.632, 93.595, "NH-37", 0.72),
    ],
    road_polyline=[
        (92.200, 26.130), (92.340, 26.210), (92.515, 26.225), (92.685, 26.348),
        (92.935, 26.535), (92.995, 26.585), (93.360, 26.615), (93.595, 26.632),
    ],
    river_polyline=[
        (92.150, 26.380), (92.350, 26.430), (92.580, 26.495), (92.840, 26.585),
        (93.120, 26.645), (93.380, 26.690), (93.620, 26.710),
    ],
    fault_polyline=[(92.280, 26.080), (92.750, 26.180), (93.250, 26.350)],
)

ARUNACHAL_NH13 = CorridorSpec(
    id="arunachal-nh13-siang",
    name="Arunachal NH-13 Siang-Pasighat Corridor",
    state_region="Arunachal Pradesh",
    primary_hazard="both",
    center_lon=95.18,
    center_lat=28.18,
    zoom=9.0,
    h3_resolution=7,
    k_ring=1,
    description="Siang valley highway corridor combining steep Himalayan rockslides and flash-flood surge zones.",
    waypoints=[
        Waypoint("Pasighat Siang Fan", 28.066, 95.326, "NH-13", 0.80),
        Waypoint("Rengging Gorge", 28.138, 95.278, "NH-13", 0.85),
        Waypoint("Pangin Confluence", 28.214, 94.991, "NH-13", 0.88),
        Waypoint("Boleng Slope", 28.328, 94.958, "NH-13", 0.74),
    ],
    road_polyline=[(95.326, 28.066), (95.278, 28.138), (94.991, 28.214), (94.958, 28.328)],
    river_polyline=[(95.340, 28.050), (95.260, 28.150), (95.000, 28.220), (94.960, 28.340)],
    fault_polyline=[(95.150, 28.080), (95.050, 28.250)],
)

MEGHALAYA_NH6 = CorridorSpec(
    id="meghalaya-nh6-sonapur",
    name="Meghalaya NH-6 Sonapur Landslide & Plateau",
    state_region="Meghalaya",
    primary_hazard="landslide",
    center_lon=92.35,
    center_lat=25.25,
    zoom=9.3,
    h3_resolution=7,
    k_ring=1,
    description="High-rainfall Jaintia Hills highway corridor including the chronic Sonapur tunnel/rockslide stretch.",
    waypoints=[
        Waypoint("Jowai Escarpment", 25.448, 92.202, "NH-6", 0.62),
        Waypoint("Khliehriat Ridge", 25.357, 92.365, "NH-6", 0.72),
        Waypoint("Sonapur Slide Zone", 25.114, 92.362, "NH-6", 0.93),
        Waypoint("Ratacherra Foothills", 25.035, 92.389, "NH-6", 0.76),
    ],
    road_polyline=[(92.202, 25.448), (92.365, 25.357), (92.362, 25.114), (92.389, 25.035)],
    river_polyline=[(92.240, 25.400), (92.380, 25.200), (92.410, 25.030)],
    fault_polyline=[(92.180, 25.250), (92.420, 25.100)],
)

NAGALAND_NH29 = CorridorSpec(
    id="nagaland-nh29-kohima",
    name="Nagaland NH-29 Dimapur-Kohima Corridor",
    state_region="Nagaland",
    primary_hazard="landslide",
    center_lon=93.96,
    center_lat=25.76,
    zoom=9.5,
    h3_resolution=7,
    k_ring=1,
    description="Disang shale rock-cut corridor between Chumukedima, Piphema, and Kohima along NH-29.",
    waypoints=[
        Waypoint("Chumukedima Gate", 25.792, 93.792, "NH-29", 0.70),
        Waypoint("Pagla Pahar Cut", 25.774, 93.854, "NH-29", 0.91),
        Waypoint("Piphema Valley", 25.745, 93.962, "NH-29", 0.79),
        Waypoint("Kohima Zubza", 25.698, 94.065, "NH-29", 0.82),
    ],
    road_polyline=[(93.792, 25.792), (93.854, 25.774), (93.962, 25.745), (94.065, 25.698)],
    river_polyline=[(93.800, 25.780), (93.910, 25.750), (94.030, 25.710)],
    fault_polyline=[(93.820, 25.730), (94.050, 25.680)],
)

MANIPUR_NH2 = CorridorSpec(
    id="manipur-nh2-loktak",
    name="Manipur NH-2 & Loktak Basin Corridor",
    state_region="Manipur",
    primary_hazard="both",
    center_lon=93.92,
    center_lat=24.85,
    zoom=9.0,
    h3_resolution=7,
    k_ring=1,
    description="Senapati-Kangpokpi hill road-cut corridor draining into the Imphal-Loktak floodplain.",
    waypoints=[
        Waypoint("Mao-Senapati Saddle", 25.265, 94.022, "NH-2", 0.84),
        Waypoint("Kangpokpi Slope", 25.146, 93.974, "NH-2", 0.78),
        Waypoint("Imphal River Basin", 24.817, 93.936, "NH-2", 0.74),
        Waypoint("Loktak Marsh Plain", 24.558, 93.814, "NH-2", 0.88),
    ],
    road_polyline=[(94.022, 25.265), (93.974, 25.146), (93.936, 24.817), (93.814, 24.558)],
    river_polyline=[(93.990, 25.100), (93.940, 24.820), (93.830, 24.560)],
    fault_polyline=[(94.050, 25.200), (93.880, 24.650)],
)

MIZORAM_NH54 = CorridorSpec(
    id="mizoram-nh54-aizawl",
    name="Mizoram NH-306/54 Aizawl Ridge Corridor",
    state_region="Mizoram",
    primary_hazard="landslide",
    center_lon=92.71,
    center_lat=23.95,
    zoom=9.1,
    h3_resolution=7,
    k_ring=1,
    description="Steep sandstone-shale ridge highway connecting Vairengte, Kolasib, and Aizawl.",
    waypoints=[
        Waypoint("Vairengte Foothills", 24.496, 92.762, "NH-306", 0.65),
        Waypoint("Kolasib Ridge", 24.225, 92.678, "NH-306", 0.77),
        Waypoint("Seling-Aizawl Cut", 23.736, 92.717, "NH-54", 0.89),
    ],
    road_polyline=[(92.762, 24.496), (92.678, 24.225), (92.717, 23.736)],
    river_polyline=[(92.720, 24.450), (92.650, 24.180), (92.680, 23.740)],
    fault_polyline=[(92.780, 24.300), (92.700, 23.720)],
)

TRIPURA_NH8 = CorridorSpec(
    id="tripura-nh8-gomati",
    name="Tripura NH-8 & Gomati Flood Corridor",
    state_region="Tripura",
    primary_hazard="flood",
    center_lon=91.62,
    center_lat=23.82,
    zoom=9.1,
    h3_resolution=7,
    k_ring=1,
    description="NH-8 Atharamura hill cut and Gomati/Howrah alluvial floodplains around Agartala and Udaipur.",
    waypoints=[
        Waypoint("Ambassa Manu Basin", 23.924, 91.854, "NH-8", 0.76),
        Waypoint("Atharamura Hill Cut", 23.848, 91.712, "NH-8", 0.81),
        Waypoint("Agartala Howrah Plain", 23.831, 91.286, "NH-8", 0.84),
        Waypoint("Udaipur Gomati Bank", 23.534, 91.491, "NH-8", 0.87),
    ],
    road_polyline=[(91.854, 23.924), (91.712, 23.848), (91.286, 23.831), (91.491, 23.534)],
    river_polyline=[(91.860, 23.900), (91.500, 23.540), (91.270, 23.820)],
    fault_polyline=[(91.760, 23.950), (91.660, 23.620)],
)

PILOT_CORRIDORS: Dict[str, CorridorSpec] = {
    NH10_SIKKIM.id: NH10_SIKKIM,
    ASSAM_SUBBASIN.id: ASSAM_SUBBASIN,
    ARUNACHAL_NH13.id: ARUNACHAL_NH13,
    MEGHALAYA_NH6.id: MEGHALAYA_NH6,
    NAGALAND_NH29.id: NAGALAND_NH29,
    MANIPUR_NH2.id: MANIPUR_NH2,
    MIZORAM_NH54.id: MIZORAM_NH54,
    TRIPURA_NH8.id: TRIPURA_NH8,
}
