# Keep object bodies out of S3 scans

The owner needs to index a multi-terabyte photo backup without transferring it to the NAS. We chose bucket listings and selective object metadata requests, accepting that some matches will remain uncertain even when a download could settle them. An opaque ETag alone cannot resolve that uncertainty.
