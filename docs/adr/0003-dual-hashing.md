# Calculate the compatibility checksum during the first attached scan

A future S3 comparison may have only an upload-time MD5 to work with. Reading every disk again would be costly, so attached scans calculate BLAKE3 and MD5 from the same stream by default, accepting extra CPU work on fast storage. Only BLAKE3 establishes a verified content match, while MD5 agreement with size remains separate evidence.
