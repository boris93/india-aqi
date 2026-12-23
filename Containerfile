# Only the app and the certificates it needs to read CPCB's feed over HTTPS.
# .github/workflows/publish.yml puts both next to this file before building.
FROM scratch
ARG TARGETARCH
COPY ca-certificates.crt /etc/ssl/certs/
COPY --chmod=755 india-aqi-${TARGETARCH} /india-aqi
USER 65532:65532
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/india-aqi"]
