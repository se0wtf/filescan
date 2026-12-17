# Keep the inventory in local SQLite

The inventory stores file observations and changes, even when the data being scanned spans tens of terabytes. A single private server can serialize short writes, so we chose embedded SQLite at a configurable local path to avoid maintaining a separate PostgreSQL service and two sets of migrations. Concurrent ingestion, history pruning and large comparisons are the workloads that could justify revisiting this choice.
