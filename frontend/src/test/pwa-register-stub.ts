function registerSWStub() {
  return {
    needRefresh: [false, () => {}],
    offlineReady: [false, () => {}],
    updateServiceWorker: () => {},
  };
}

export {registerSWStub as useRegisterSW};
