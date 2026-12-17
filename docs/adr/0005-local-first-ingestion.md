# Finish a portable inventory before upload

Laptop scans must survive a disconnected drive and an unavailable VPN. We chose local finalization and automatic end-of-scan delivery over progressive upload, trading live server progress for independent scanning, retry without the drive and a local baseline for future scans. The next normal connected scan automatically sends all completed pending inventories across libraries, so reconnecting a drive is unnecessary to retry its earlier delivery.
