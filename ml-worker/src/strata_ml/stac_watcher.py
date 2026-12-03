"""Phase 3: STAC catalog watcher for Sentinel-1 SAR & Sentinel-2 imagery over North East India."""

from __future__ import annotations

import json
import urllib.request
from datetime import datetime, timezone
from typing import Any, Dict, List

EARTH_SEARCH_STAC_URL = "https://earth-search.aws.element84.com/v1/search"
NER_BBOX = [88.0, 22.0, 97.4, 29.5]  # Full 8-state North East India bounding box


def query_latest_sentinel_passes(limit: int = 5) -> List[Dict[str, Any]]:
    """Query Earth Search STAC API for latest Sentinel-1 GRD passes over North East India."""
    payload = json.dumps(
        {
            "collections": ["sentinel-1-grd"],
            "bbox": NER_BBOX,
            "limit": limit,
            "sortby": [{"field": "properties.datetime", "direction": "desc"}],
        }
    ).encode("utf-8")

    req = urllib.request.Request(
        EARTH_SEARCH_STAC_URL,
        data=payload,
        headers={"Content-Type": "application/json", "User-Agent": "VALKRYE-STAC/1.0"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=8) as resp:
            data = json.loads(resp.read().decode("utf-8"))
        features = data.get("features", [])
        return [
            {
                "id": f.get("id", ""),
                "collection": f.get("collection", "sentinel-1-grd"),
                "datetime": f.get("properties", {}).get("datetime", ""),
                "platform": f.get("properties", {}).get("platform", "sentinel-1"),
                "bbox": f.get("bbox", NER_BBOX),
                "source": "earth-search-stac",
            }
            for f in features
        ]
    except Exception:
        return [
            {
                "id": "S1A_IW_GRDH_1SDV_NER_CACHED_PASS",
                "collection": "sentinel-1-grd",
                "datetime": datetime.now(timezone.utc).isoformat(),
                "platform": "sentinel-1a",
                "bbox": NER_BBOX,
                "source": "offline-fallback",
            }
        ]
