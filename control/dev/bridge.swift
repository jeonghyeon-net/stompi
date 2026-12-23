// The Bluetooth of the Mac for main.dart. "scan" writes a line for every
// advertisement of a pedal: the name that the Mac gives it, the strength, what
// the pedal tells in hexadecimal, and its name. "connect" and the name that the
// Mac gives it joins standard input and output to that pedal, until it goes away.
import CoreBluetooth
import Foundation

let service = CBUUID(string: "5f7a0001-8d4e-4b0f-9c57-73746f6d7069")
let toPedal = CBUUID(string: "5f7a0002-8d4e-4b0f-9c57-73746f6d7069")
let toPhone = CBUUID(string: "5f7a0003-8d4e-4b0f-9c57-73746f6d7069")

let wanted = CommandLine.arguments.count > 2 ? CommandLine.arguments[2] : nil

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
    switch manager.state {
    case .poweredOn:
      manager.scanForPeripherals(
        withServices: [service], options: [CBCentralManagerScanOptionAllowDuplicatesKey: true])
    case .poweredOff, .unauthorized, .unsupported: exit(2)
    default: break
    }
  }

  func centralManager(
    _ manager: CBCentralManager, didDiscover found: CBPeripheral,
    advertisementData told: [String: Any],
    rssi strength: NSNumber
  ) {
    let address = found.identifier.uuidString
    guard let wanted else {
      let tells = told[CBAdvertisementDataManufacturerDataKey] as? Data ?? Data()
      let company = tells.starts(with: [0xff, 0xff])
      let identity = company ? tells.dropFirst(2).map { String(format: "%02x", $0) }.joined() : ""
      let name = told[CBAdvertisementDataLocalNameKey] as? String ?? ""
      let line = "\(address)\t\(strength)\t\(identity)\t\(name)\n"
      FileHandle.standardOutput.write(Data(line.utf8))
      return
    }
    if address != wanted || pedal != nil { return }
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
