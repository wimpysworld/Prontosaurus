package com.neuron.app.tonto;

import java.io.ByteArrayOutputStream;
import java.io.PrintStream;
import java.nio.file.Files;
import java.nio.file.Paths;
import java.security.MessageDigest;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.Map;

/**
 * Prints what Tonto reads from a CCF file, one line per object. Each distinct
 * object has one id, so a repeated id is a shared object. "@" is the file
 * offset that Tonto read the object from.
 */
public class Dump
{
	private static final PrintStream out = System.out;
	private static final Map<Object, String> ids = new IdentityHashMap<>();
	private static final Map<String, Integer> next = new HashMap<>();
	private static final StringBuilder shared = new StringBuilder();

	public static void main(String args[]) throws Exception
	{
		ByteArrayOutputStream log = new ByteArrayOutputStream();
		Debug.logToStream(new PrintStream(log, true));

		byte file[] = Files.readAllBytes(Paths.get(args[0]));
		CCF ccf = new CCF();
		ccf.load(args[0]);
		CCFHeader h = ccf.header();

		out.println("file size=" + file.length + " sha256=" + sha(file));
		BufferedFile raw = new BufferedFile(file);
		String stored = "outside file";
		String computed = "not computed";
		if (h.crc1Pos >= 0 && h.crc1Pos + 2 <= file.length)
		{
			raw.seek(h.crc1Pos);
			stored = hex(raw.getShort() & 0xffff, 4);
			computed = hex(raw.getCRC(h.crc1Pos), 4);
		}
		out.println("crc pos1=" + h.crc1Pos + " pos2=" + h.crc2Pos + " stored=" + stored + " computed=" + computed);
		out.println("header version=" + str(h.version) + " id1=" + str(h.id1) + " id2=" + str(h.id2));
		out.println("header modified=" + String.format("%04d-%02d-%02d %02d:%02d:%02d",
			h.year, h.month, h.day, h.hour, h.minute, h.seconds));
		out.println("header capability=" + hex(h.capability, 8) + " attrPos=" + h.attrPos + " attr=" + hex(h.attr, 8)
			+ " factory=" + h.isFactoryCCF() + " configReadOnly=" + h.isConfigReadOnly() + " homeReadOnly=" + h.isHomeReadOnly());
		out.println("header color=" + h.hasColor() + " timers=" + h.hasTimers() + " udb=" + h.hasUDB()
			+ (h.hasColor() ? " channelID=" + h.channelID : ""));
		StringBuilder models = new StringBuilder();
		for (ProntoModel m : ProntoModel.getModelByCapability(h.capability))
		{
			models.append(' ').append(m.getName()).append('(').append(m.getScreenSize().width).append('x')
				.append(m.getScreenSize().height).append(',').append(m.getMemory()).append(')');
		}
		out.println("header models=" + models.toString().trim());

		devices("home", h.firstHome);
		devices("device", h.firstDevice);
		devices("macro", h.firstMacro);
		int i = 0;
		for (CCFPanel p = h.macroPanel; p != null; p = p.next) { panel("macroPanel[" + i++ + "]", p, ""); }
		i = 0;
		for (CCFTimer t = h.firstTimer; t != null; t = t.next)
		{
			out.println("timer[" + i++ + "] " + id(t) + " start=" + t.startDays + "/" + t.startTime
				+ " end=" + t.endDays + "/" + t.endTime);
			action("  startAction", t.startAction);
			action("  endAction", t.endAction);
		}
		if (i == 0) { out.println("timers none"); }

		out.print(shared);
		for (String line : log.toString().split("\n"))
		{
			if (!line.isEmpty()) { out.println("tonto.log " + line.replaceFirst("^\\d+ ", "")); }
		}
	}

	private static void devices(String list, CCFDevice d)
	{
		int i = 0;
		for (; d != null; d = d.next)
		{
			out.println(list + "[" + i++ + "] " + id(d) + " name=" + str(d.name) + " attr=" + hex(d.attr, 2)
				+ " iconUnselected=" + id(d.iconUnselected) + " iconSelected=" + id(d.iconSelected)
				+ (d.getHeader().hasColor() ? " rfExtender=" + d.rfExtender : ""));
			actions("  action", d.action);
			CCFHardKey keys[] = d.getHardKeys();
			for (int k = 0; k < keys.length; k++)
			{
				if (keys[k].getName() != null) { out.println("  key[" + k + " " + keys[k].getLabel() + "] name=" + str(keys[k].getName())); }
				actions("  key[" + k + " " + keys[k].getLabel() + "]", keys[k].getActionList());
			}
			int n = 0;
			for (CCFPanel p = d.firstPanel; p != null; p = p.next) { panel("panel[" + n++ + "]", p, "  "); }
		}
		if (i == 0) { out.println(list + " none"); }
	}

	private static void panel(String label, CCFPanel p, String in)
	{
		out.println(in + label + " " + id(p) + " name=" + str(p.name) + " hidden=" + p.hidden + " children=" + p.count1);
		children(p.child, in + "  ");
	}

	private static void children(CCFChild c[], String in)
	{
		for (int i = 0; c != null && i < c.length; i++)
		{
			if (c[i] == null) { out.println(in + "child[" + i + "] null"); continue; }
			String at = in + "child[" + i + "] pos=" + c[i].intX + "," + c[i].intY + " ";
			if (c[i].isFrame())
			{
				CCFFrame f = c[i].getFrame();
				out.println(at + id(f) + " size=" + f.width + "x" + f.height + " name=" + str(f.name) + " font=" + font(f.fontSize)
					+ " colors=" + color(f.colors, f.getHeader()) + " icon=" + id(f.icon) + " children=" + f.count1);
				children(f.child, in + "  ");
			}
			else
			{
				CCFButton b = c[i].getButton();
				out.println(at + id(b) + " size=" + b.width + "x" + b.height + " name=" + str(b.name) + " idtag=" + str(b.idtag)
					+ " font=" + font(b.fontSize));
				out.println(in + "  state inactive,unselected icon=" + id(b.iconIU) + " colors=" + color(b.colorIU, b.getHeader()));
				out.println(in + "  state inactive,selected icon=" + id(b.iconIS) + " colors=" + color(b.colorIS, b.getHeader()));
				out.println(in + "  state active,unselected icon=" + id(b.iconAU) + " colors=" + color(b.colorAU, b.getHeader()));
				out.println(in + "  state active,selected icon=" + id(b.iconAS) + " colors=" + color(b.colorAS, b.getHeader()));
				actions(in + "  actions", b.actions);
			}
		}
	}

	private static void actions(String label, CCFActionList l)
	{
		if (l == null) { return; }
		out.println(label + " " + id(l) + " count=" + l.count1);
		String in = label.replaceFirst("\\S.*", "") + "  ";
		for (int i = 0; i < l.count1; i++) { action(in + "[" + i + "]", l.action[i]); }
	}

	private static void action(String label, CCFAction a)
	{
		String s = label + " type=" + a.type + " ";
		switch (a.type)
		{
			case CCFAction.ACT_IRCODE: s += "ir code=" + id(a.action2); break;
			case CCFAction.ACT_ALIAS_BUTTON: s += "buttonAlias device=" + id(a.action1) + " button=" + id(a.action2); break;
			case CCFAction.ACT_JUMP_PANEL:
			case CCFAction.ACT_MARANTZ_JUMP:
				s += a.isSpecialJump() ? "jump special=" + hex(a.p2, 8) : "jump device=" + id(a.action1) + " panel=" + id(a.action2);
				break;
			case CCFAction.ACT_DELAY: s += "delay ms=" + a.p2; break;
			case CCFAction.ACT_ALIAS_KEY: s += "keyAlias device=" + id(a.action1) + " key=" + a.p2; break;
			case CCFAction.ACT_ALIAS_DEV: s += "deviceAlias device=" + id(a.action1); break;
			case CCFAction.ACT_TIMER: s += "timer timer=" + id(a.action2); break;
			case CCFAction.ACT_BEEP: s += "beep p2=" + hex(a.p2, 8); break;
			default: s += "p1=" + hex(a.p1, 8) + " p2=" + hex(a.p2, 8);
		}
		out.println(s);
	}

	// Returns the object's id. The first call for an icon or an IR code also
	// queues its content line.
	private static String id(CCFNode n)
	{
		if (n == null) { return "null"; }
		String id = ids.get(n);
		if (id != null) { return id; }
		String kind = n.cname().substring(3);
		id = kind + "#" + next.merge(kind, 1, Integer::sum) + "@" + n.getFilePosition();
		ids.put(n, id);
		if (n instanceof CCFIcon)
		{
			CCFIcon i = (CCFIcon)n;
			shared.append("icon ").append(id).append(" size=").append(i.width).append('x').append(i.height)
				.append(" type=").append(hex(i.type & 0xffff, 4)).append(" compressed=").append(i.isCompressed())
				.append(" bytes=").append(i.data.length).append(" sha256=").append(sha(i.data))
				.append(" pixels.sha256=").append(pixels(i)).append('\n');
		}
		if (n instanceof CCFIRCode)
		{
			CCFIRCode c = (CCFIRCode)n;
			shared.append("ir ").append(id).append(" name=").append(str(c.name)).append(" bytes=").append(c.data.length)
				.append(" code=").append(c.getCode()).append('\n');
		}
		return id;
	}

	// Digest of Tonto's decoded pixels: row by row, one byte per pixel. For a
	// grey image the byte is the level 0 to 3, 0 is black. For a colour image it
	// is the first index with that colour.
	private static String pixels(CCFIcon icon)
	{
		try
		{
			int rgb[] = icon.getRGBImage();
			byte b[] = new byte[icon.width * icon.height];
			for (int i = 0; i < b.length; i++) { b[i] = (byte)(icon.isColor() ? index(rgb[i]) : CCFColor.rgbToGrayIndex(rgb[i])); }
			return sha(b);
		}
		catch (RuntimeException e)
		{
			return "error:" + e.getClass().getSimpleName();
		}
	}

	private static int index(int rgb)
	{
		java.awt.Color all[] = CCFColor.getColorModel(true);
		for (int i = 0; i < all.length; i++)
		{
			if (all[i].getRGB() == rgb) { return i; }
		}
		throw new IllegalArgumentException("no index");
	}

	private static String color(int c, CCFHeader h)
	{
		boolean ext = h.hasColor();
		return hex(c, ext ? 8 : 2) + "(fg=" + CCFColor.getForegroundIndex(c, ext) + ",bg=" + CCFColor.getBackgroundIndex(c, ext) + ")";
	}

	private static String font(int f)
	{
		return f + "(" + CCFFont.getAWTSize(f) + "pt)";
	}

	private static String hex(int v, int digits)
	{
		return String.format("0x%0" + digits + "x", v);
	}

	private static String str(String s)
	{
		if (s == null) { return "null"; }
		StringBuilder b = new StringBuilder("\"");
		for (char c : s.toCharArray())
		{
			if (c == '"' || c == '\\') { b.append('\\').append(c); }
			else if (c < 0x20 || c > 0x7e) { b.append(String.format("\\x%02x", (int)c)); }
			else { b.append(c); }
		}
		return b.append('"').toString();
	}

	private static String sha(byte b[])
	{
		try
		{
			StringBuilder s = new StringBuilder();
			for (byte x : MessageDigest.getInstance("SHA-256").digest(b)) { s.append(String.format("%02x", x)); }
			return s.toString();
		}
		catch (java.security.NoSuchAlgorithmException e)
		{
			throw new RuntimeException(e);
		}
	}
}
