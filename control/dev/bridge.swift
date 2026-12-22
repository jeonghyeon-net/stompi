// Joins standard input and output to the pedal's Bluetooth service, until the
// pedal goes away.
import CoreBluetooth
import Foundation

let service = CBUUID(string: "5f7a0001-8d4e-4b0f-9c57-73746f6d7069")
let toPedal = CBUUID(string: "5f7a0002-8d4e-4b0f-9c57-73746f6d7069")
let toPhone = CBUUID(string: "5f7a0003-8d4e-4b0f-9c57-73746f6d7069")

class Bridge: NSObject, CBCentralManagerDelegate, CBPeripheralDelegate {
  var central: CBCentralManager!
  var pedal: CBPeripheral?
  var writer: CBCharacteristic?
  var out = Data()
  let input = DispatchSource.makeReadSource(fileDescriptor: 0, queue: .main)
  var paused = false

  override init() {
    super.init()
    input.setEventHandler { [self] in
      var bytes = [UInt8](repeating: 0, count: 4096)
      let count = read(0, &bytes, bytes.count)
      if count <= 0 { exit(0) }
      out.append(contentsOf: bytes[..<count])
      flush()
      if out.count > 32768 && !paused {
        paused = true
        input.suspend()
      }
    }
    input.resume()
    central = CBCentralManager(delegate: self, queue: .main)
  }

  func centralManagerDidUpdateState(_ manager: CBCentralManager) {
    if manager.state == .poweredOn { manager.scanForPeripherals(withServices: [service]) }
  }

  func centralManager(
    _ manager: CBCentralManager, didDiscover found: CBPeripheral,
    advertisementData _: [String: Any],
    rssi _: NSNumber
  ) {
    manager.stopScan()
    pedal = found
    found.delegate = self
    manager.connect(found)
  }

  func centralManager(_: CBCentralManager, didConnect pedal: CBPeripheral) {
    pedal.discoverServices([service])
  }
  func centralManager(_: CBCentralManager, didFailToConnect _: CBPeripheral, error _: Error?) {
    exit(1)
  }
  func centralManager(_: CBCentralManager, didDisconnectPeripheral _: CBPeripheral, error _: Error?)
  { exit(1) }

  func peripheral(_ pedal: CBPeripheral, didDiscoverServices _: Error?) {
    if let service = pedal.services?.first {
      pedal.discoverCharacteristics([toPedal, toPhone], for: service)
    }
  }

  func peripheral(
    _ pedal: CBPeripheral, didDiscoverCharacteristicsFor service: CBService, error _: Error?
  ) {
    if let sender = service.characteristics?.first(where: { $0.uuid == toPhone }) {
      pedal.setNotifyValue(true, for: sender)
    }
  }

  func peripheral(
    _: CBPeripheral, didUpdateNotificationStateFor sender: CBCharacteristic, error _: Error?
  ) {
    writer = sender.service?.characteristics?.first(where: { $0.uuid == toPedal })
    flush()
  }

  func peripheral(_: CBPeripheral, didUpdateValueFor sender: CBCharacteristic, error _: Error?) {
    if let data = sender.value { FileHandle.standardOutput.write(data) }
  }

  func peripheralIsReady(toSendWriteWithoutResponse _: CBPeripheral) { flush() }

  func flush() {
    guard let pedal, let writer else { return }
    let most = pedal.maximumWriteValueLength(for: .withoutResponse)
    while !out.isEmpty && pedal.canSendWriteWithoutResponse {
      pedal.writeValue(Data(out.prefix(most)), for: writer, type: .withoutResponse)
      out = Data(out.dropFirst(most))
    }
    if paused && out.count < 8192 {
      paused = false
      input.resume()
    }
  }
}

signal(SIGPIPE, SIG_IGN)
let bridge = Bridge()
RunLoop.main.run()
