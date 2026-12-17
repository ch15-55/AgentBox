FROM python:3.13-slim
COPY main.py /runner.py
WORKDIR /work
USER 65532:65532
ENTRYPOINT ["python","-IBu","/runner.py"]
