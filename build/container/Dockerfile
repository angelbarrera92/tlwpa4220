# hadolint ignore=DL3007
FROM gcr.io/distroless/static-debian12:nonroot

#checkov:skip=CKV_DOCKER_2: distroless static ships no shell or HTTP client; probe the exporter /healthz endpoint instead
COPY tlwpa4220 /tlwpa4220

USER nonroot:nonroot

CMD ["/tlwpa4220"]
