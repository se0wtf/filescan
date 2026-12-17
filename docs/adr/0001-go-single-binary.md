# Share one Go executable between the NAS and laptops

The owner needs a standalone laptop tool and a NAS service with the same scan behavior. We chose Go for a shared scanner and CLI with an embedded React and TypeScript web build, so the same distribution can serve browsers without a separate frontend runtime. Rust offered finer control over allocation, but that benefit did not outweigh the simpler build and distribution workflow for this workload.
