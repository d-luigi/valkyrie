FROM python:3.12-slim

WORKDIR /app

RUN apt-get update && apt-get install -y --no-install-recommends \
    libpq5 \
    && rm -rf /var/lib/apt/lists/*

COPY pyproject.toml ./
COPY src ./src

RUN pip install --no-cache-dir ".[db]"

CMD ["python", "-m", "strata_ml.cli", "build-pilot", "--out", "/data/seed/corridors_h3.json"]
