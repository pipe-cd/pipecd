# pipedev: A Command Line Tool for Developing PipeCD Plugins

Generate a new stage plugin, for example next to your checkout of this repository:

```console
go run ./cmd/pipedev init --name my-plugin --module github.com/your-org/my-plugin --output-dir ../my-plugin
```

Add `--kind deployment` to generate a deployment plugin instead.
