FROM busybox:1.37.0@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
RUN mkdir -p /fixtures/a /fixtures/b /fixtures/nas /state && chown 65532:65532 /fixtures/* /state
COPY tests/docker /tests
COPY bin/filescan /usr/bin/filescan
COPY bin/s3-audit /usr/bin/s3-audit
ENV HOME=/state
USER 65532:65532
