FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
COPY --chmod=755 filescan /usr/local/bin/filescan
ENV HOME=/state FILESCAN_DATABASE=/state/filescan.db FILESCAN_LISTEN=0.0.0.0:8080 FILESCAN_ROOTS=/source TMPDIR=/state
USER 65532:65532
WORKDIR /state
ENTRYPOINT ["/usr/local/bin/filescan"]
CMD ["serve"]
